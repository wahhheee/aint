package native

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

func connect(t *testing.T, e *Endpoint) (*Channel, <-chan reply) {
	t.Helper()
	out := make(chan reply, 8)
	c := e.Connect(func(ctx context.Context, b []byte) {
		var r reply
		if err := jsonx.Unmarshal(b, &r); err != nil {
			t.Error(err)
			return
		}
		select {
		case out <- r:
		case <-ctx.Done():
		}
	})
	return c, out
}

func TestPrivateSessionAndResourceBoundaries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/auth/login" {
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "private", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
				_, _ = io.WriteString(w, "ok")
				return
			}
			cookie, err := r.Cookie("session")
			if err != nil || cookie.Value != "private" {
				t.Error("素材丢失登录会话")
			}
			if r.URL.Path == "/" || r.URL.Path == "/assets/missing.js" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, "shell")
				return
			}
			w.Header().Set("Content-Security-Policy", "sandbox")
			_, _ = io.WriteString(w, "image")
		}))
		c, out := connect(t, e)
		defer c.Close()
		c.Receive(jsonx.MustMarshal(message{ID: 1, Op: "request", Method: "POST", Path: "/api/v1/auth/login"}))
		if r := <-out; r.Body != "ok" || r.Status != 200 {
			t.Fatal(r)
		}
		for _, raw := range []string{"https://aint.invalid.attacker.example/", "https://evil@aint.invalid/", "file:///", "https://aint.invalid/api/v1/settings", Origin + "/%2e%2e/api/v1/assets", Origin + "/%2fapi/v1/auth/status", Origin + "/a/../api/v1/auth/status"} {
			if e.Resource(t.Context(), raw).Status != 403 {
				t.Errorf("错误放行 %s", raw)
			}
		}
		for _, route := range []string{"/app", "/app/play/abc", "/app/new/route?a=b", "/app/api/v1/auth/status"} {
			if got := e.Resource(t.Context(), Origin+route); got.Status != 200 || string(got.Data) != "shell" {
				t.Fatalf("%s 未限定到内置文档", route)
			}
		}
		for _, path := range []string{"/", "/app-extra/", "/index.html", "/assets/missing.js", "/app/%2e%2e/api/v1/settings"} {
			if e.Resource(t.Context(), Origin+path).Status != 403 {
				t.Errorf("意外放行 %s", path)
			}
		}
		asset := Origin + "/api/v1/assets/" + strings.Repeat("a", 64) + "?w=80"
		got := e.Resource(t.Context(), asset)
		if string(got.Data) != "image" || got.Header.Get("Content-Security-Policy") != "sandbox" {
			t.Fatal("素材权限或隔离策略错误")
		}
	})
}

func TestConcurrentUploadAndSubscriptionCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan bool, 2)
		e := New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/events") {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: 一\n\n")
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Error(err)
				}
				<-r.Context().Done()
				ended <- true
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				ended <- true
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write(data)
		}))
		c, out := connect(t, e)
		send := func(m message) { c.Receive(jsonx.MustMarshal(m)) }
		send(message{ID: 1, Op: "request", Path: "/api/v1/events", Method: "GET"})
		if r := <-out; r.Op != "events" || r.Body != "data: 一\n\n" {
			t.Fatal(r)
		}
		send(message{ID: 2, Op: "upload", Method: "POST", Path: "/api/v1/uploads"})
		for _, part := range []string{"\x00a", "中文", ""} {
			if r := <-out; r.Op != "ready" || r.ID != 2 {
				t.Fatal(r)
			}
			if part == "" {
				send(message{ID: 2, Op: "finish"})
			} else {
				send(message{ID: 2, Op: "chunk", Chunk: []byte(part)})
			}
		}
		if r := <-out; r.Status != 201 || r.Body != "\x00a中文" {
			t.Fatal(r)
		}
		send(message{ID: 1, Op: "cancel"})
		<-ended
		send(message{ID: 3, Op: "upload", Method: "POST", Path: "/api/v1/uploads"})
		if r := <-out; r.Op != "ready" || r.ID != 3 {
			t.Fatal(r)
		}
		c.Close()
		<-ended
		synctest.Wait()
		if len(out) != 0 || len(c.active) != 0 {
			t.Fatal("换页后还有未释放的调用或迟到响应")
		}
	})
}
