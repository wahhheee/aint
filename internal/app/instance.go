package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// instanceInfo 写在 <数据目录>/instance.json，用于"同一数据目录只运行一个实例"（SET-06）。
//
// 旧版服务没有文件锁，升级期间仍需探测。同一数据目录的新版进程另外持有系统文件锁。
type instanceInfo struct {
	InstanceID string `json:"instance_id"`
	PID        int    `json:"pid"`
	URL        string `json:"url"`
	StartedAt  int64  `json:"started_at"`
}

// runningInstance 返回该数据目录下正在运行的实例地址（没有则返回空）。
func runningInstance(ctx context.Context, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var info instanceInfo
	if jsonx.Unmarshal(b, &info) != nil || info.InstanceID == "" || !localURL(info.URL) {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL+"/api/v1/system/health", nil)
	if err != nil {
		return ""
	}
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }() // 只读一个小响应体，关闭错误无影响
	var health struct {
		InstanceID string `json:"instance_id"`
	}
	if resp.StatusCode != http.StatusOK || jsonx.UnmarshalRead(io.LimitReader(resp.Body, 64<<10), &health) != nil || health.InstanceID != info.InstanceID {
		return ""
	}
	return info.URL
}

// 数据目录可能由另一台机器复制而来。旧版只会写入本机 IP 和实际监听的端口。
func localURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" || raw != "http://"+u.Host {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	all, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range all {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// RunningInstance 返回数据目录中仍在运行的服务地址，供离线维护命令检测冲突。
func RunningInstance(ctx context.Context, dirs Dirs) string {
	return runningInstance(ctx, dirs.Instance)
}

func writeInstance(path string, info instanceInfo) error {
	b, err := jsonx.MarshalIndent(info)
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(path, b, 0o644)
}
