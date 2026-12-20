package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

type Status struct {
	Current   string     `json:"current"`
	Automatic bool       `json:"automatic"`
	CheckedAt int64      `json:"checked_at"`
	Target    *Candidate `json:"target,omitzero"`
	Busy      string     `json:"busy"`
	Received  int64      `json:"received"`
	Ready     bool       `json:"ready"`
	Problem   string     `json:"problem,omitzero"`
}

// Package 只交给宿主。页面不能提供安装地址、校验值或参数。
type Package struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// Manager 的生命周期和核心进程一致。Activity 重建、页面导航不会丢弃下载。
type Manager struct {
	mu           sync.Mutex
	work         sync.WaitGroup
	client       *http.Client
	disabledFile string
	file         string
	name         string
	status       Status
	retryAt      time.Time
	cancel       context.CancelFunc
}

func New(current, cache string) *Manager {
	// 关闭标记保存在本机资料库内，独立于系统可清理的下载目录和 WebView 缓存。
	disabledFile := filepath.Join(cache, "updates", "automatic.disabled")
	_, prefErr := os.Stat(disabledFile)
	name := windowsAsset
	if runtime.GOOS == "android" {
		// Engine 把 TMPDIR 设为 Android cacheDir，供只读 FileProvider 定向授权。
		name, cache = androidAsset, os.TempDir()
	}
	m := &Manager{
		client: githubClient(), file: filepath.Join(cache, "updates", name), name: name,
		disabledFile: disabledFile, status: Status{Current: current, Automatic: errors.Is(prefErr, os.ErrNotExist)},
	}
	if version(current) == "" || development.MatchString(current) {
		m.status.Problem = "开发构建无法比较发布版本，请使用带版本号的安装包"
	}
	return m
}

// Wait 由管道在取消进程上下文、停止接收新请求后调用。
func (m *Manager) Wait() { m.work.Wait() }

const checkInterval = 6 * time.Hour

func (m *Manager) Command(ctx context.Context, action, expected string) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if action == "updatePreference" {
		// 必须先落盘再应答。Android 在用户切到后台后可能立即结束应用进程。
		var err error
		switch expected {
		case "off":
			err = fsx.WriteFileAtomic(m.disabledFile, nil, fsx.PrivateFilePerm)
		case "on":
			err = os.Remove(m.disabledFile)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		default:
			return Status{}, errors.New("无效的更新偏好")
		}
		if err != nil {
			return Status{}, errors.New("无法保存更新偏好，请检查本机目录的写入权限")
		}
		m.status.Automatic = expected == "on"
		return m.status, nil
	}
	if version(m.status.Current) == "" || development.MatchString(m.status.Current) {
		return m.status, nil
	}
	if m.status.Busy != "" {
		if action == "updateCancel" && m.status.Busy == "download" {
			m.cancel()
		}
		return m.status, nil
	}
	switch action {
	case "updateAuto", "updateCheck":
		if action == "updateAuto" && (!m.status.Automatic || time.Now().Before(m.retryAt)) {
			break
		}
		m.status.Busy = "check"
		m.status.Problem = ""
		m.work.Go(func() { m.check(ctx, action == "updateAuto") })
	case "updateDownload":
		c := m.status.Target
		if c == nil || expected != c.Version {
			return Status{}, errChanged
		}
		if !m.status.Ready {
			ctx, cancel := context.WithCancel(ctx)
			m.cancel = cancel
			m.status.Busy = "download"
			m.status.Problem = ""
			m.work.Go(func() {
				defer cancel()
				m.retrieve(ctx, c)
			})
		}
	case "updateStatus", "updateCancel":
	default:
		return Status{}, errors.New("未知的更新操作")
	}
	return m.status, nil
}

// 磁盘上只记住“此版本没有更新”的时间。恢复已下载的文件前，必须重新从仓库取得可信摘要。
type lastCheck struct {
	Current string `json:"current"`
	At      int64  `json:"at"`
}

func (m *Manager) check(ctx context.Context, auto bool) {
	m.mu.Lock()
	current := m.status.Current
	useCache := auto && m.status.CheckedAt == 0
	m.mu.Unlock()
	stamp := m.file + ".json"
	if useCache {
		var prev lastCheck
		b, err := os.ReadFile(stamp)
		if err == nil && jsonx.Unmarshal(b, &prev) == nil && prev.Current == current {
			when := time.UnixMilli(prev.At)
			if age := time.Since(when); age >= 0 && age < checkInterval {
				m.mu.Lock()
				m.status.CheckedAt = prev.At
				m.status.Busy = ""
				m.retryAt = when.Add(checkInterval)
				m.mu.Unlock()
				return
			}
		}
	}
	target, err := latest(ctx, m.client, version(current), m.name)
	ready := false
	now := time.Now()
	if err == nil {
		if target == nil {
			_ = fsx.WriteFileAtomic(stamp, jsonx.MustMarshal(lastCheck{current, now.UnixMilli()}), fsx.PrivateFilePerm)
		} else {
			_ = os.Remove(stamp)
			ready = matches(m.file, target)
		}
		if !ready {
			_ = os.Remove(m.file)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Busy = ""
	if err != nil {
		m.status.Problem = err.Error()
		m.retryAt = now.Add(15 * time.Minute)
		return
	}
	m.retryAt = now.Add(checkInterval)
	m.status = Status{Current: current, Automatic: m.status.Automatic, CheckedAt: now.UnixMilli(), Target: target, Ready: ready}
}

func matches(path string, c *Candidate) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != c.Size {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, c.Size+1))
	return err == nil && n == c.Size && hex.EncodeToString(h.Sum(nil)) == c.SHA256
}

func (m *Manager) retrieve(ctx context.Context, c *Candidate) {
	err := download(ctx, m.client, c, m.name, m.file, func(n int64) {
		m.mu.Lock()
		m.status.Received = n
		m.mu.Unlock()
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancel = nil
	m.status.Busy = ""
	m.status.Received = 0
	if ctx.Err() != nil {
		_ = os.Remove(m.file)
		return
	}
	if err == nil {
		m.status.Ready = true
	} else {
		m.status.Problem = err.Error()
	}
}

var errChanged = errors.New("更新版本已变化，请重新检查")

func (m *Manager) Install(expected string) (Package, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.status.Target
	if m.status.Busy != "" || !m.status.Ready || c == nil || c.Version != expected {
		return Package{}, errChanged
	}
	if !matches(m.file, c) {
		m.status.Ready = false
		m.status.Problem = errIntegrity.Error()
		return Package{}, errIntegrity
	}
	return Package{Path: m.file, Version: c.Version, SHA256: c.SHA256}, nil
}
