package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/wahhheee/aint/internal/server"
)

// WebOptions 只接受本机或全部 IPv4 接口。端口 0 表示自动选择。
type WebOptions struct {
	LAN       bool `json:"lan"`
	Port      int  `json:"port"`
	AllowOpen bool `json:"allowOpen"`
}

type WebStatus struct {
	Running bool     `json:"running"`
	LAN     bool     `json:"lan"`
	Port    int      `json:"port"`
	URLs    []string `json:"urls"`
}

type webListener struct {
	mu      sync.Mutex
	current *webSession
}

type webSession struct {
	server *http.Server
	socket net.Listener
	cancel context.CancelFunc
	lan    bool
	port   int
}

func (n *Native) WebStatus() WebStatus {
	n.web.mu.Lock()
	current := n.web.current
	n.web.mu.Unlock()
	if current == nil {
		return WebStatus{URLs: []string{}}
	}
	port := strconv.Itoa(current.port)
	urls := []string{"http://127.0.0.1:" + port}
	if current.lan && !n.opts.Sandboxed {
		// 只给出局域网地址。手机从系统当前网络信息读取，不依赖 Android 受限的 netlink 接口。
		addresses, _ := net.InterfaceAddrs()
		for _, addr := range addresses {
			if ip, ok := addr.(*net.IPNet); ok && ip.IP.To4() != nil && ip.IP.IsPrivate() {
				urls = append(urls, "http://"+net.JoinHostPort(ip.IP.String(), port))
			}
		}
		slices.Sort(urls[1:])
	}
	return WebStatus{Running: true, LAN: current.lan, Port: current.port, URLs: slices.Compact(urls)}
}

func (n *Native) StartWeb(ctx context.Context, opts WebOptions) error {
	if opts.Port < 0 || opts.Port > 65535 {
		return errors.New("端口须在 1 至 65535 之间，留空可自动选择")
	}
	// 启动、导入和退出串行。关闭监听不等待资料库锁，以便能中断缓慢的上传。
	if !n.documents.TryLock() {
		return errors.New("请等待当前文件操作完成")
	}
	defer n.documents.Unlock()
	n.web.mu.Lock()
	defer n.web.mu.Unlock()
	if n.web.current != nil {
		return errors.New("已启动 Web 服务")
	}
	if n.svc == nil {
		return errors.New("运行时已关闭")
	}
	if n.svc.api.Access.Damaged() {
		return errors.New("请先在应用内重置访问密码")
	}
	host := "127.0.0.1"
	if opts.LAN {
		if !opts.AllowOpen && !n.svc.api.Access.Enabled() {
			return errors.New("请先设置访问密码，或确认允许无密码访问")
		}
		host = "0.0.0.0"
	}
	ln, err := listenOn(ctx, "tcp4", Options{Listen: host, Port: opts.Port})
	if err != nil {
		if opts.Port != 0 {
			return fmt.Errorf("端口 %d 不可用，请换一个端口或留空", opts.Port)
		}
		return err
	}
	api := n.svc.api
	api.Info.Listen = ln.Addr().String()
	api.Sandboxed = true
	browser := server.New(api)
	base, cancel := context.WithCancel(n.ctx)
	session := &webSession{socket: ln, lan: opts.LAN, port: ln.Addr().(*net.TCPAddr).Port, cancel: cancel}
	session.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n.serve(w, r, browser)
		}),
		BaseContext:       func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		IdleTimeout:       90 * time.Second,
		// 事件订阅没有固定时长，关闭服务时通过取消上下文和连接中止它。
		ErrorLog: slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}
	n.web.current = session
	go func() {
		if err := session.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Warn("Web 服务停止", "err", err)
			n.web.mu.Lock()
			if n.web.current == session {
				n.web.closeLocked()
			}
			n.web.mu.Unlock()
			n.trimIfHidden()
		}
	}()
	return nil
}

func (n *Native) StopWeb() {
	n.web.mu.Lock()
	n.web.closeLocked()
	n.web.mu.Unlock()
	n.trimIfHidden()
}

// SetWebPassword 由本机处理器持有 gate 读锁时调用。共享状态可能已在另一个页面改变，
// 必须与 StartWeb 检查密码的步骤互斥，避免无意间把已保护的局域网端口变为公开端口。
func (n *Native) SetWebPassword(password string) error {
	n.web.mu.Lock()
	defer n.web.mu.Unlock()
	if password == "" && n.web.current != nil && n.web.current.lan {
		n.web.closeLocked()
	}
	return n.svc.api.Access.SetPassword("", password, true)
}

func (l *webListener) closeLocked() {
	if s := l.current; s != nil {
		l.current = nil
		s.cancel()
		_ = s.server.Close()
		// 用户可能在 Serve 的 goroutine 开始之前就关掉了开关。
		_ = s.socket.Close()
	}
}
