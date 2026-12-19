package hostpipe

import (
	"bytes"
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

// 云盘提供的流可能在任何位置断开。截断的数据不能变成可确认的预览，下一份文档仍能导入。
func TestMobileDocumentStream(t *testing.T) {
	core, err := app.OpenNative(t.Context(), app.Options{DataDir: t.TempDir(), Sandboxed: true})
	if err != nil {
		t.Fatal(err)
	}
	gui, child := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- Serve(core, child, child) }()
	t.Cleanup(func() {
		_ = gui.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
		_ = child.Close()
		_ = core.Close()
	})
	_ = gui.SetDeadline(time.Now().Add(15 * time.Second))
	p := pipe{out: gui}
	send := func(h header, data []byte) {
		t.Helper()
		if err := p.send(h, data); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (header, []byte) {
		t.Helper()
		h, data, err := readFrame(gui)
		if err != nil {
			t.Fatal(err)
		}
		return h, data
	}
	_, _ = read()
	send(header{Kind: "document", Action: "preview", ID: 1, File: filepath.Join(t.TempDir(), "test.zip")}, nil)
	if h, _ := read(); !strings.Contains(h.Error, "选择器") {
		t.Fatal("移动端接受了本地路径", h)
	}
	send(header{Kind: "document", Action: "backup", ID: 2}, nil)
	var archive bytes.Buffer
	for {
		h, data := read()
		if h.ID != 2 || h.Error != "" {
			t.Fatal(h)
		}
		if h.Kind == "document" {
			break
		}
		archive.Write(data)
	}
	if archive.Len() < 10 {
		t.Fatal("未收到导出数据")
	}
	send(header{Kind: "document", Action: "preview", ID: 3}, nil)
	send(header{Kind: "data", ID: 3}, archive.Bytes()[:10])
	send(header{Kind: "end", ID: 3, Error: "canceled"}, nil)
	if h, _ := read(); h.Error == "" || h.Value != "" {
		t.Fatal("截断的文件应报告错误", h)
	}
	send(header{Kind: "document", Action: "preview", ID: 4}, nil)
	for archive.Len() > 0 {
		send(header{Kind: "data", ID: 4}, archive.Next(8192))
	}
	send(header{Kind: "end", ID: 4}, nil)
	h, _ := read()
	var preview struct {
		Token string `json:"token"`
	}
	if h.ID != 4 || jsonx.Unmarshal([]byte(h.Value), &preview) != nil || preview.Token == "" {
		t.Fatal(h)
	}
	send(header{Kind: "document", Action: "restore", Value: preview.Token, ID: 5}, nil)
	if h, _ := read(); h.Error != "" || h.Value != "ok" {
		t.Fatal(h)
	}
	// 独立备份页的授权不建立全局会话，也不能为第二个文件重复使用。
	send(header{Kind: "document", Action: "prepareRescue", ID: 6}, nil)
	h, _ = read()
	if h.Error != "" || h.Value == "" {
		t.Fatal(h)
	}
	permit := h.Value
	send(header{Kind: "document", Action: "rescue", Value: permit, ID: 7}, nil)
	var size int
	for {
		h, body := read()
		if h.Error != "" || h.ID != 7 {
			t.Fatal(h)
		}
		if h.Kind == "document" {
			break
		}
		size += len(body)
	}
	send(header{Kind: "document", Action: "rescue", Value: permit, ID: 8}, nil)
	if h, _ := read(); size == 0 || h.Kind != "document" || h.Error == "" {
		t.Fatal("备份授权必须只生效一次", h)
	}
}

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
