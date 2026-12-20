package app

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/provider"
)

func TestEncryptedTransferAndRollback(t *testing.T) {
	ctx := t.Context()
	n := openForWeb(t, t.TempDir())
	const first = "source-test-value"
	const second = "destination-test-value"
	password := "跨设备测试 " + t.Name()
	p, err := n.svc.api.Providers.Create(ctx, provider.ProviderInput{Name: "供应商甲", Protocol: "anthropic", APIKey: first, Headers: map[string]string{"X-Test": "ok"}})
	if err != nil {
		t.Fatal(err)
	}
	secrets := n.svc.api.Secrets
	if err := secrets.Set("github_token", "test-token"); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Set("provider:orphan", "unused"); err != nil {
		t.Fatal(err)
	}
	request := func(d Document) preview {
		t.Helper()
		body, err := n.Document(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		var result preview
		if strings.Contains(body, first) || strings.Contains(body, second) || strings.Contains(body, password) || strings.Contains(body, "test-token") {
			t.Fatal("响应包含凭据")
		}
		if body != "" && body != "ok" {
			if err := jsonx.Unmarshal([]byte(body), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	command := func(action, token, password string, keys bool) Document {
		return Document{Action: action, Value: string(jsonx.MustMarshal(transferOptions{Token: token, Password: password, IncludeKeys: keys}))}
	}
	backup := func(keys bool) []byte {
		t.Helper()
		var out bytes.Buffer
		d := command("backupEncrypted", "", password, keys)
		d.Output = &out
		request(d)
		if !strings.HasPrefix(out.String(), "age-encryption.org/v1") || bytes.Contains(out.Bytes(), []byte(first)) || bytes.Contains(out.Bytes(), []byte("manifest.json")) {
			t.Fatal("未加密整份备份")
		}
		return out.Bytes()
	}
	key := func(want string) {
		t.Helper()
		var ref string
		if err := n.db.Read().QueryRowContext(ctx, "SELECT secret_ref FROM providers WHERE id=?", p.ID).Scan(&ref); err != nil {
			t.Fatal(err)
		}
		if n.svc.api.Secrets.ModelKey(ref) != want {
			t.Fatal("模型密钥未按选择迁移")
		}
		if token, err := n.svc.api.Secrets.Resolve("github_token"); err != nil || token != "local-token" {
			t.Fatal("本机授权被替换")
		}
	}
	with, without := backup(true), backup(false)
	if _, err = n.svc.api.Providers.Update(ctx, p.ID, provider.ProviderInput{APIKey: second}); err != nil {
		t.Fatal(err)
	}
	if err = secrets.Set("github_token", "local-token"); err != nil {
		t.Fatal(err)
	}
	selectFile := func(b []byte) preview { return request(Document{Action: "preview", Input: bytes.NewReader(b)}) }
	reject := func(d Document) {
		t.Helper()
		if _, err := n.Document(ctx, d); err == nil {
			t.Fatal("意外接受了无效确认或错误密码")
		}
	}
	damaged := bytes.Clone(with)
	damaged[len(damaged)-1] ^= 1
	locked := selectFile(damaged)
	reject(command("unlock", locked.Token, password, true))
	if _, err := os.Stat(n.stagingPath()); !os.IsNotExist(err) {
		t.Fatal("损坏的文件留下了明文暂存")
	}
	locked = selectFile(with)
	if !locked.Locked || locked.KeyCount != 0 {
		t.Fatal("解锁前暴露了备份内容")
	}
	reject(command("restore", locked.Token, "", false))
	reject(command("unlock", locked.Token, "wrong-password", false))
	key(second)
	unlocked := request(command("unlock", locked.Token, password, false))
	if unlocked.Locked || !unlocked.Encrypted || unlocked.KeyCount != 1 || unlocked.Summary.Providers != 1 {
		t.Fatal("密钥数量或预览错误")
	}
	reject(command("restore", locked.Token, "", true))
	request(command("restore", unlocked.Token, "", true))
	key(first)
	old := request(Document{Action: "rollback"})
	request(command("restore", old.Token, "", true))
	key(second)
	unlocked = request(command("unlock", selectFile(with).Token, password, false))
	request(command("restore", unlocked.Token, "", false))
	key("")
	unlocked = request(command("unlock", selectFile(without).Token, password, false))
	if unlocked.KeyCount != 0 {
		t.Fatal("选择排除凭据后仍能恢复密钥")
	}
	request(Document{Action: "discard", Value: unlocked.Token})
	reject(command("restore", unlocked.Token, "", false))
}
