package desktop

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// 保持事件订阅的同时进行备份与切换。能捕获等待旧订阅退出、读写交错和页面代际错误。
func TestReplaceWhileSubscribed(t *testing.T) {
	dir := t.TempDir()
	opts := app.Options{DataDir: dir, FakeLLM: "demo"}
	core, err := app.OpenNative(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Close() })
	if unlock, err := app.LockData(core.Dirs); !errors.Is(err, app.ErrInUse) {
		if unlock != nil {
			unlock()
		}
		t.Fatalf("未对同目录互斥：%v", err)
	}
	gui, child := net.Pipe()
	t.Cleanup(func() { _ = gui.Close(); _ = child.Close() })
	if err := gui.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- Serve(core, child, child) }()
	p := pipe{out: gui}
	send := func(h header, b []byte) {
		t.Helper()
		if err := p.send(h, b); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (header, []byte) {
		t.Helper()
		h, b, err := readFrame(gui)
		if err != nil {
			t.Fatal(err)
		}
		return h, b
	}
	if h, _ := read(); h.Kind != "ready" {
		t.Fatal(h)
	}
	page := 1
	send(header{Kind: "attach", Page: page}, nil)
	request := func(id int, method, path, body string) {
		t.Helper()
		send(header{Kind: "message", Page: page}, jsonx.MustMarshal(map[string]any{
			"id": id, "op": "request", "method": method, "path": "/api/v1/" + path, "body": body, "type": "application/json",
		}))
	}
	assertResult := func(id int, op string, status int) string {
		t.Helper()
		h, b := read()
		var result struct {
			ID     int    `json:"id"`
			Op     string `json:"op"`
			Status int    `json:"status"`
			Body   string `json:"body"`
		}
		if jsonx.Unmarshal(b, &result) != nil || h.Page != page || result.ID != id || result.Op != op || result.Status != status {
			t.Fatalf("响应不匹配：%+v %s", h, b)
		}
		return result.Body
	}
	file := filepath.Join(t.TempDir(), "移动端.aint.zip")
	document := func(action, value string) header {
		t.Helper()
		send(header{Kind: "document", ID: 10, Action: action, File: file, Value: value}, nil)
		for {
			h, _ := read()
			if h.Kind == "document" {
				return h
			}
			if h.Kind != "message" || h.Page != page {
				t.Fatal(h)
			}
		}
	}
	const password = `{"password":"仅用于测试的口令"}`
	request(1, "PUT", "auth/password", password)
	assertResult(1, "response", http.StatusNoContent)
	if h := document("backup", ""); h.Error == "" {
		t.Fatal("未解锁时可以导出")
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("未授权写入文件")
	}
	request(2, "POST", "auth/login", password)
	assertResult(2, "response", http.StatusOK)
	request(3, "GET", "events", "")
	assertResult(3, "events", http.StatusOK)
	if h := document("backup", ""); h.Error != "" {
		t.Fatal(h)
	}
	request(4, "PATCH", "settings", `{"theme":"dark"}`)
	assertResult(4, "response", http.StatusOK)
	h := document("preview", "")
	var preview struct {
		Token string `json:"token"`
	}
	if jsonx.Unmarshal([]byte(h.Value), &preview) != nil || preview.Token == "" {
		t.Fatal(h)
	}
	if h := document("restore", "wrong"); h.Error == "" {
		t.Fatal("错误的确认号可以覆盖数据库")
	}
	if h := document("restore", preview.Token); h.Error != "" {
		t.Fatal(h)
	}
	page++
	send(header{Kind: "attach", Page: page}, nil)
	request(5, "POST", "auth/login", password)
	assertResult(5, "response", http.StatusOK)
	request(6, "GET", "settings", "")
	if strings.Contains(assertResult(6, "response", http.StatusOK), `"theme":"dark"`) {
		t.Fatal("恢复后仍然读取旧设置")
	}
	if h := document("restore", preview.Token); h.Error == "" {
		t.Fatal("允许重复提交同一次恢复")
	}
	_ = gui.Close()
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	unlock, err := app.LockData(core.Dirs)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}
