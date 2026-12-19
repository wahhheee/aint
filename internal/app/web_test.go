package app

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/provider"
)

func openForWeb(t *testing.T, dir string) *Native {
	t.Helper()
	n, err := OpenNative(t.Context(), Options{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := n.Close(); err != nil {
			t.Error(err)
		}
	})
	return n
}

func uiCall(t *testing.T, n *Native, method, path, body string, code int) string {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), method, "https://localhost/api/v1/"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	n.ServeUI(w, r)
	if w.Code != code || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("本机 %s：%d %s", path, w.Code, w.Body)
	}
	return w.Body.String()
}

// 两个入口共用一套模型和资料库，登录边界却完全独立。必须走真实套接字验证回环请求也受保护。
func TestNativeAndBrowserAccess(t *testing.T) {
	dir := t.TempDir()
	n := openForWeb(t, dir)
	if err := n.StartWeb(t.Context(), WebOptions{LAN: true}); err == nil || n.WebStatus().Running {
		t.Fatal("未确认就允许无密码共享")
	}
	const first = `{"password":"口令一-1234"}`
	const second = `{"password":"口令二-5678"}`
	const clearPassword = `{"password":""}`
	uiCall(t, n, "PUT", "auth/password", first, 204)
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	n = openForWeb(t, dir)
	if n.WebStatus().Running {
		t.Fatal("启动时不应开放端口")
	}
	uiCall(t, n, "GET", "works", "", 200)
	if err := n.StartWeb(t.Context(), WebOptions{}); err != nil {
		t.Fatal(err)
	}
	state := n.WebStatus()
	if len(state.URLs) != 1 || !strings.HasPrefix(state.URLs[0], "http://127.0.0.1:") {
		t.Fatal(state)
	}

	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	request := func(method, path, body string, code int) string {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), method, state.URLs[0]+"/api/v1/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		r.Header.Set("X-AINT-Native", "true")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != code {
			t.Fatalf("浏览器 %s：%d %s %v", path, res.StatusCode, b, err)
		}
		return string(b)
	}
	request("GET", "settings", "", 401)
	request("PUT", "auth/password", clearPassword, 401)
	request("POST", "auth/login", first, 200)
	request("PUT", "auth/password", second, 401)
	request("PUT", "auth/password", clearPassword, 401)
	if !strings.Contains(request("POST", "works/import", `{"source":"dev","path":"."}`, 400), "文件选择器") {
		t.Fatal("浏览器被允许指定宿主路径")
	}
	request("PATCH", "settings", `{"theme":"dark"}`, 200)
	if !strings.Contains(uiCall(t, n, "GET", "settings", "", 200), `"theme":"dark"`) {
		t.Fatal("应用与浏览器的设置没有同步")
	}
	uiCall(t, n, "PUT", "auth/password", second, 204)
	request("GET", "settings", "", 401)
	request("POST", "auth/login", second, 200)
	uiCall(t, n, "DELETE", "auth/sessions", "", 204)
	request("GET", "settings", "", 401)
	uiCall(t, n, "PUT", "auth/password", clearPassword, 204)
	request("GET", "settings", "", 200)
	n.StopWeb()
	if n.WebStatus().Running {
		t.Fatal("手动停止后仍在监听")
	}
	if err := n.StartWeb(t.Context(), WebOptions{Port: state.Port}); err != nil {
		t.Fatal(err)
	}
	request("GET", "settings", "", 200)
}

// 即使密码记录已损坏，本机仍能打开存档、修改或清除密码，网络端在修复前不能降级放行。
func TestRepairWebAccessLocally(t *testing.T) {
	dir := t.TempDir()
	dirs, err := ResolveDirs(dir)
	if err != nil {
		t.Fatal(err)
	}
	secrets, err := provider.OpenSecrets(dirs.Secrets)
	if err != nil {
		t.Fatal(err)
	}
	if err := secrets.Set("access", `{"salt":"lost"}`); err != nil {
		t.Fatal(err)
	}
	n := openForWeb(t, dir)
	uiCall(t, n, "GET", "works", "", 200)
	if !strings.Contains(uiCall(t, n, "GET", "auth/status", "", 200), `"damaged":true`) {
		t.Fatal("未提示修复访问密码")
	}
	if n.StartWeb(t.Context(), WebOptions{AllowOpen: true}) == nil {
		t.Fatal("损坏的密码不能开启监听")
	}
	uiCall(t, n, "PUT", "auth/password", `{"password":"repaired-123"}`, 204)
	if err := n.StartWeb(t.Context(), WebOptions{}); err != nil {
		t.Fatal(err)
	}
	// 复用本机套接字模拟共享模式，不在测试机上向外开放端口。
	n.web.mu.Lock()
	n.web.current.lan = true
	n.web.mu.Unlock()
	uiCall(t, n, "PUT", "auth/password", `{"password":""}`, 204)
	if n.WebStatus().Running {
		t.Fatal("直接清除密码应同时停止共享")
	}
}

func TestExportDuringWebUpload(t *testing.T) {
	n := openForWeb(t, t.TempDir())
	if err := n.StartWeb(t.Context(), WebOptions{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	// 收到 100 Continue 后，服务端已开始读取请求正文，此时暂缓上传。
	reading := make(chan struct{})
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{Got100Continue: func() { close(reading) }})
	reader, writer := io.Pipe()
	defer func() { _ = writer.Close() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.WebStatus().URLs[0]+"/api/v1/works/import", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Expect", "100-continue")
	req.Header.Set("Content-Type", "application/json")
	done := make(chan error, 1)
	go func() {
		r, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = r.Body.Close()
		}
		done <- err
	}()
	select {
	case <-reading:
	case err := <-done:
		t.Fatal("请求过早结束", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	d := Document{Action: "backup", Output: io.Discard}
	if _, err := n.Document(ctx, d); err == nil || ctx.Err() != nil {
		t.Fatal("导出未及时报告忙碌", err)
	}
	n.StopWeb()
	if _, err := n.Document(ctx, d); err != nil {
		t.Fatal("停止共享后仍然无法导出", err)
	}
}

// 恢复必须先断开浏览器，尤其不能让旧页面的长连接留在新资料库。
func TestRestoreStopsWebWithSubscription(t *testing.T) {
	n := openForWeb(t, t.TempDir())
	if err := n.StartWeb(t.Context(), WebOptions{}); err != nil {
		t.Fatal(err)
	}
	state := n.WebStatus()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, state.URLs[0]+"/api/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	var archive bytes.Buffer
	if _, err = n.Document(t.Context(), Document{Action: "backup", Output: &archive}); err != nil {
		t.Fatal(err)
	}
	result, err := n.Document(t.Context(), Document{Action: "preview", Input: &archive})
	var p preview
	if err != nil || jsonx.Unmarshal([]byte(result), &p) != nil || p.Token == "" {
		t.Fatal(result, err)
	}
	if _, err = n.Document(t.Context(), Document{Action: "restore", Value: "wrong"}); err == nil || !n.WebStatus().Running {
		t.Fatal("错误的恢复请求干扰了当前资料库")
	}
	if _, err = n.Document(t.Context(), Document{Action: "restore", Value: p.Token}); err != nil {
		t.Fatal(err)
	}
	if n.WebStatus().Running {
		t.Fatal("恢复后仍在共享")
	}
	if c, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", r.URL.Host); err == nil {
		_ = c.Close()
		t.Fatal("旧的监听端口尚未释放")
	}
	uiCall(t, n, "GET", "settings", "", 200)
}
