package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/transfer"
)

// Document 的路径和流只能由系统文件选择器提供。页面传入的密码只在当前操作中使用。
type Document struct {
	Action string
	Value  string
	Input  io.Reader
	Output io.Writer
	Folder string // 仅限 Windows 原生目录选择器，不能从页面的 Value 取路径。
}

type preview struct {
	Token     string           `json:"token"`
	Summary   transfer.Summary `json:"summary"`
	Legacy    bool             `json:"legacy,omitzero"`
	Locked    bool             `json:"locked,omitzero"`
	Encrypted bool             `json:"encrypted,omitzero"`
	KeyCount  int              `json:"key_count"`
}

type transferOptions struct {
	Token       string `json:"token"`
	Password    string `json:"password"`
	IncludeKeys bool   `json:"include_keys"`
}

func (n *Native) stagingPath() string { return filepath.Join(n.Dirs.Tmp, "pending.aint.zip") }

func (n *Native) clearStaging() {
	_ = os.Remove(n.stagingPath())
	_ = os.Remove(n.stagingPath() + ".age")
	_ = os.RemoveAll(n.stagingPath() + ".legacy")
	// 系统在复制过程中终止进程时，WriteAtomic 的清理回调可能没有执行。
	files, _ := os.ReadDir(n.Dirs.Tmp)
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".tmp-pending.aint.zip-") && file.Type().IsRegular() {
			_ = os.Remove(filepath.Join(n.Dirs.Tmp, file.Name()))
		}
	}
	n.pending = preview{}
}

// 浏览器上传会在读取正文期间占用资料库。给普通操作留出完成时间，慢连接不能让
// 导出一直卡在系统选择器里，也不能占着文件锁阻止应用退出。
func (n *Native) lockForExport(ctx context.Context) error {
	if n.gate.TryLock() {
		return nil
	}
	retry := time.NewTicker(25 * time.Millisecond)
	defer retry.Stop()
	timeout := time.NewTimer(time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("仍有请求正在处理，请等待完成或关闭 Web 服务后重试")
		case <-retry.C:
			if n.gate.TryLock() {
				return nil
			}
		}
	}
}

func (n *Native) Document(ctx context.Context, d Document) (string, error) {
	if !n.documents.TryLock() {
		return "", errors.New("请等待上一次文件操作完成")
	}
	defer n.documents.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if d.Action == "discard" {
		if d.Value == n.pending.Token {
			n.clearStaging()
		}
		return "", nil
	}

	var options transferOptions
	switch d.Action {
	case "restore", "unlock", "backupEncrypted":
		if d.Action == "restore" && ids.Valid(d.Value) {
			options.Token = d.Value
		} else if jsonx.Unmarshal([]byte(d.Value), &options) != nil {
			return "", errors.New("无效的备份参数")
		}
	}
	if d.Action == "restore" || d.Action == "unlock" {
		if options.Token == "" || options.Token != n.pending.Token || n.pending.Locked != (d.Action == "unlock") {
			return "", errors.New("预览已失效，请重新选择数据包")
		}
	}
	if d.Action == "restore" {
		if options.IncludeKeys && n.pending.KeyCount == 0 {
			return "", errors.New("预览中没有可导入的密钥")
		}
		// 先断开网络，再等在途调用退出。慢速上传和事件订阅不能阻止恢复或跨到新库。
		n.StopWeb()
	}
	// 文件选择和预览不影响读取。导入和导出独占业务请求，避免稿件与数据库来自两个时刻。
	switch d.Action {
	case "backup", "backupEncrypted":
		if err := n.lockForExport(ctx); err != nil {
			return "", err
		}
		defer n.gate.Unlock()
	case "restore":
		n.gate.Lock()
		defer n.gate.Unlock()
	default:
		n.gate.RLock()
		defer n.gate.RUnlock()
	}
	if n.svc == nil {
		return "", errors.New("运行时已关闭")
	}
	lib := transfer.New(n.db)
	switch d.Action {
	case "backup", "backupEncrypted":
		if d.Output == nil {
			return "", errors.New("未选择导出位置")
		}
		if err := n.svc.api.Runtime.RequireIdle(); err != nil {
			return "", err
		}
		if d.Action == "backupEncrypted" {
			keys := n.svc.api.Secrets
			if !options.IncludeKeys {
				keys = nil
			}
			return "ok", lib.WriteEncrypted(ctx, d.Output, options.Password, keys)
		}
		return "ok", lib.Write(ctx, d.Output)
	case "download":
		workID, versionID, ok := strings.Cut(d.Value, "/")
		if !ok || !ids.Valid(versionID) || d.Output == nil {
			return "", errors.New("作品版本无效")
		}
		return "ok", n.svc.api.Works.Export(ctx, workID, versionID, d.Output)
	case "rollback":
		path, err := lib.Previous()
		if err != nil {
			return "", err
		}
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return n.preview(ctx, f, "", transfer.PreviousCredentials(n.svc.api.Secrets, path))
	case "previewFolder":
		if n.Sandboxed() || !filepath.IsAbs(d.Folder) {
			return "", errors.New("请使用系统文件夹选择器")
		}
		lock, err := n.checkSource(d.Folder)
		if err != nil {
			return "", err
		}
		if lock != nil {
			defer func() { _ = lock.Close() }()
		}
		return n.preview(ctx, nil, d.Folder, transfer.Credentials{})
	case "preview":
		if d.Input == nil {
			return "", errors.New("未选择数据包")
		}
		return n.preview(ctx, d.Input, "", transfer.Credentials{})
	case "unlock":
		path := n.stagingPath()
		s, err := transfer.Unlock(ctx, path+".age", path, options.Password)
		if err != nil {
			return "", err
		}
		_ = os.Remove(path + ".age")
		return n.prepare(preview{Summary: s, Encrypted: true}), nil
	case "restore":
		// 确认号只使用一次，包括当前存在生成任务、无法取得独占访问权的情况。
		defer n.clearStaging()
		if err := n.svc.api.Runtime.RequireIdle(); err != nil {
			return "", err
		}
		// 完成后重建运行时，丢弃旧模型连接、作品编译缓存、事件游标和存档会话。
		// 即使恢复失败，也应重新打开原有数据库。
		secrets := n.svc.api.Secrets
		var keys transfer.Credentials
		if options.IncludeKeys {
			keys = n.pending.Summary.Keys
		}
		err := n.stop()
		if err == nil {
			err = lib.ReplaceWithKeys(ctx, n.stagingPath(), secrets, keys)
		}
		if startErr := n.start(); startErr != nil {
			return "", errors.Join(err, fmt.Errorf("重新打开数据库失败，请重启应用：%w", startErr))
		}
		return "ok", err
	default:
		return "", errors.New("未知的文件操作")
	}
}

// preview 在应用私有目录固定选中的内容，确认时不重新打开可能变化的系统文档。
func (n *Native) preview(ctx context.Context, src io.Reader, folder string, previous transfer.Credentials) (string, error) {
	n.clearStaging()
	path := n.stagingPath()
	if src != nil {
		err := fsx.WriteAtomic(path, fsx.PrivateFilePerm, func(w io.Writer) error {
			size, err := io.Copy(w, io.LimitReader(src, transfer.MaxInputSize+1))
			if err != nil {
				return err
			}
			if size > transfer.MaxInputSize {
				return errors.New("数据包过大")
			}
			return ctx.Err()
		})
		if err != nil {
			return "", err
		}
		encrypted, err := transfer.Encrypted(path)
		if err == nil && encrypted {
			err = os.Rename(path, path+".age")
		}
		if err != nil {
			n.clearStaging()
			return "", err
		}
		if encrypted {
			return n.prepare(preview{Locked: true, Encrypted: true}), nil
		}
	}
	s, legacy, err := transfer.PrepareImport(ctx, path, folder)
	if err != nil {
		n.clearStaging()
		return "", err
	}
	if previous.Count() > 0 && !legacy {
		s.Keys = previous
	}
	return n.prepare(preview{Summary: s, Legacy: legacy}), nil
}

func (n *Native) prepare(p preview) string {
	p.Token = ids.New()
	p.KeyCount = p.Summary.Keys.Count()
	n.pending = p
	return string(jsonx.MustMarshal(p))
}

// 只尝试锁定已存在的锁文件。老版本可能没有锁文件，不能为此修改所选目录。
func (n *Native) checkSource(folder string) (*os.File, error) {
	current, err := os.Stat(n.Dirs.DB)
	if err != nil {
		return nil, err
	}
	other, err := os.Stat(filepath.Join(folder, "aint.db"))
	if err == nil && os.SameFile(current, other) {
		return nil, errors.New("这是当前正在使用的数据目录，请选择另一份旧版 aint-data")
	}
	f, err := os.Open(filepath.Join(folder, ".aint.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
