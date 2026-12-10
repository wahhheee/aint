package settings

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/store"
)

func TestRetiredAudioSettings(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "aint.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, dir); err != nil {
		t.Fatal(err)
	}
	const old = `{"reading":{"font_size":22},"audio":{"muted":true,"master":0.3},"theme":"dark"}`
	if err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?)", key, old)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	cur, err := svc.Get(ctx)
	if err != nil || cur.Reading.FontSize != 22 || cur.Theme != "dark" {
		t.Fatalf("读取旧设置：%+v，%v", cur, err)
	}
	if _, err := svc.Patch(ctx, []byte(`{"audio":{"muted":false}}`)); err == nil {
		t.Fatal("设置 API 应拒绝已移除的字段")
	}
	cur, err = svc.Patch(ctx, []byte(`{"onboarded":true}`))
	if err != nil || !cur.Onboarded || cur.Reading.FontSize != 22 || cur.Theme != "dark" {
		t.Fatalf("写回后应保留原有偏好：%+v，%v", cur, err)
	}
	var raw string
	if err := db.Read().QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var fields map[string]jsonx.Value
	if err := jsonx.Unmarshal([]byte(raw), &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["audio"]; ok {
		t.Fatal("保存设置后应丢弃退役字段")
	}
}
