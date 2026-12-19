package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/wahhheee/aint/internal/buildinfo"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/logx"
	"github.com/wahhheee/aint/internal/prompts"
	"github.com/wahhheee/aint/internal/server"
	"github.com/wahhheee/aint/internal/store"
)

// Native 持有进程内运行时。窗口、Activity 和渲染器都可独立重建，不占用 TCP 端口。
type Native struct {
	Dirs     Dirs
	opts     Options
	db       *store.DB
	unlock   func()
	closeLog func() error

	// 普通调用持有读锁。事件订阅只在注册时持锁，停机时先取消再等待它们退出。
	gate      sync.RWMutex
	svc       *services
	ctx       context.Context
	cancel    context.CancelFunc
	streams   sync.WaitGroup
	documents sync.Mutex
	pending   string
	permit    backupPermit
}

func OpenNative(ctx context.Context, opts Options) (*Native, error) {
	opts.local = true
	dirs, err := ResolveDirs(opts.DataDir)
	if err != nil {
		return nil, err
	}
	if runningInstance(ctx, dirs.Instance) != "" {
		return nil, ErrInUse
	}
	unlock, err := LockData(dirs)
	if err != nil {
		return nil, err
	}
	n := &Native{Dirs: dirs, opts: opts, unlock: unlock}
	n.clearStaging()
	_, n.closeLog, err = logx.Setup(logx.Options{Level: logx.ParseLevel(opts.LogLevel), Dir: dirs.Logs})
	if err != nil {
		unlock()
		return nil, fmt.Errorf("无法初始化日志: %w", err)
	}
	n.db, err = store.Open(ctx, dirs.DB)
	if err == nil {
		err = n.db.Migrate(ctx, dirs.Backup)
	}
	if err == nil {
		err = n.start()
	}
	if err != nil {
		_ = n.Close()
		return nil, err
	}
	return n, nil
}

func (n *Native) start() error {
	n.ctx, n.cancel = context.WithCancel(context.Background())
	info := server.SystemInfo{
		Build: buildinfo.Get(), InstanceID: ids.New(), DataDir: n.Dirs.Root, LogDir: n.Dirs.Logs,
		FakeLLM: n.opts.FakeLLM != "", PromptVersion: prompts.Version, StartedAt: time.Now().UnixMilli(),
	}
	var err error
	n.svc, err = wire(n.ctx, n.db, n.Dirs, n.opts, info)
	if err != nil {
		n.cancel()
		return err
	}
	slog.Info("本机运行时已就绪", "version", info.Build.Version, "data", n.Dirs.Root)
	return nil
}

func (n *Native) Sandboxed() bool { return n.opts.Sandboxed }

func (n *Native) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 维护前发出的旧页面操作不能排队到新库执行。
	if !n.gate.TryRLock() {
		http.Error(w, "正在迁移数据", http.StatusServiceUnavailable)
		return
	}
	if n.svc == nil {
		n.gate.RUnlock()
		http.Error(w, "运行时已关闭", http.StatusServiceUnavailable)
		return
	}
	h := n.svc.server.Handler()
	if n.svc.server.IsEventStream(r) {
		n.streams.Add(1)
		defer n.streams.Done()
		ctx, cancel := context.WithCancel(r.Context())
		stop := context.AfterFunc(n.ctx, cancel)
		defer cancel()
		defer stop()
		r = r.WithContext(ctx)
		n.gate.RUnlock()
	} else {
		defer n.gate.RUnlock()
	}
	h.ServeHTTP(w, r)
}

// Background 在移动端不可见时中断生成。无需保持服务或依赖厂商的后台运行白名单。
func (n *Native) Background() {
	n.gate.RLock()
	defer n.gate.RUnlock()
	if n.svc != nil {
		n.svc.runtime.Interrupt()
		n.svc.works.Trim()
		n.svc.bus.Trim()
	}
}

func (n *Native) stop() error {
	n.permit = backupPermit{}
	if n.svc == nil {
		return nil
	}
	n.cancel()
	n.streams.Wait()
	n.svc.closeDev()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := n.svc.runtime.Shutdown(ctx)
	n.svc.tmpl.Close()
	n.svc = nil
	return err
}

func (n *Native) Close() error {
	n.documents.Lock()
	defer n.documents.Unlock()
	n.gate.Lock()
	defer n.gate.Unlock()
	if n.unlock == nil {
		return nil
	}
	defer n.unlock()
	n.unlock = nil
	n.clearStaging()
	err := n.stop()
	if n.db != nil {
		err = errors.Join(err, n.db.Close())
	}
	return errors.Join(err, n.closeLog())
}
