package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wahhheee/aint/internal/buildinfo"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/logx"
	"github.com/wahhheee/aint/internal/prompts"
	"github.com/wahhheee/aint/internal/server"
	"github.com/wahhheee/aint/internal/store"
)

// Native 持有进程内运行时。窗口、Activity 和渲染器都可独立重建，只有用户启动 Web 服务才监听端口。
type Native struct {
	Dirs     Dirs
	opts     Options
	db       *store.DB
	unlock   func()
	closeLog func() error

	// 普通调用持有读锁。事件订阅只在注册时持锁，停机时先取消再等待它们退出。
	gate      sync.RWMutex
	svc       *services
	ui        *server.Server
	web       webListener
	hidden    atomic.Bool
	ctx       context.Context
	cancel    context.CancelFunc
	streams   sync.WaitGroup
	documents sync.Mutex
	pending   preview // 仅在持有 documents 锁时访问。
}

func OpenNative(ctx context.Context, opts Options) (*Native, error) {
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
	n.ui = server.NewNative(n.svc.api, n)
	slog.Info("本机运行时已就绪", "version", info.Build.Version, "data", n.Dirs.Root)
	return nil
}

func (n *Native) Sandboxed() bool { return n.opts.Sandboxed }

// ServeUI 只交给宿主消息通道。Native 不实现 http.Handler，避免被当成网络监听器的处理器。
func (n *Native) ServeUI(w http.ResponseWriter, r *http.Request) {
	n.serve(w, r, nil)
}

func (n *Native) serve(w http.ResponseWriter, r *http.Request, browser *server.Server) {
	// 维护前发出的旧页面操作不能排队到新库执行。
	if !n.gate.TryRLock() {
		http.Error(w, "正在迁移数据", http.StatusServiceUnavailable)
		return
	}
	if n.svc == nil || r.Context().Err() != nil {
		n.gate.RUnlock()
		http.Error(w, "运行时已关闭", http.StatusServiceUnavailable)
		return
	}
	endpoint := browser
	if endpoint == nil {
		endpoint = n.ui
	}
	if endpoint.IsEventStream(r) {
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
	endpoint.Handler().ServeHTTP(w, r)
}

// SetVisible 按 Activity 的先后顺序处理。通知栏停止共享时也要重新检查应用是否可见。
func (n *Native) SetVisible(visible bool) {
	n.hidden.Store(!visible)
	if !visible {
		n.trimIfHidden()
	}
}

func (n *Native) trimIfHidden() {
	// 独占导出和恢复只允许在运行时空闲时开始。此处不能阻塞仍在读写文件的管道。
	if !n.hidden.Load() || !n.gate.TryRLock() {
		return
	}
	defer n.gate.RUnlock()
	if n.svc == nil {
		return
	}
	n.web.mu.Lock()
	if n.web.current == nil && n.hidden.Load() {
		n.svc.api.Runtime.Interrupt()
	}
	n.web.mu.Unlock()
	n.svc.api.Works.Trim()
	n.svc.api.Bus.Trim()
}

func (n *Native) stop() error {
	if n.svc == nil {
		return nil
	}
	n.cancel()
	n.streams.Wait()
	n.svc.closeDev()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := n.svc.api.Runtime.Shutdown(ctx)
	n.svc.tmpl.Close()
	n.svc = nil
	n.ui = nil
	return err
}

func (n *Native) Close() error {
	n.documents.Lock()
	defer n.documents.Unlock()
	n.StopWeb()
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
