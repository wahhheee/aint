package app

import (
	"bytes"
	"net/http/httptest"
	"testing"
	"time"
)

// 系统选择器可能在前台停留数分钟。验证和写入之间，用户也能在主窗口启用访问密码。
func TestRescueRevokedWhilePickerOpen(t *testing.T) {
	n, err := OpenNative(t.Context(), Options{DataDir: t.TempDir(), Sandboxed: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := n.Close(); err != nil {
			t.Error(err)
		}
	})
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	prepare := func() string {
		t.Helper()
		token, err := n.Document(req, Document{Action: "prepareRescue"})
		if err != nil || token == "" {
			t.Fatalf("无法开始备份 %v", err)
		}
		return token
	}
	rejected := func(token string) {
		t.Helper()
		var out bytes.Buffer
		if _, err := n.Document(req, Document{Action: "rescue", Value: token, Output: &out}); err == nil || out.Len() != 0 {
			t.Fatalf("过期凭证仍能导出 %d 字节，错误 %v", out.Len(), err)
		}
	}

	token := prepare()
	n.permit.until = time.Now().Add(-time.Second)
	rejected(token)

	token = prepare()
	if err := n.svc.access.SetPassword("", "local-only-password", false); err != nil {
		t.Fatal(err)
	}
	rejected(token)
	if n.Authorized(req) {
		t.Fatal("原生备份不应解锁主窗口")
	}
}
