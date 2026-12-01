package store

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) (*DB, string) {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(dir, "aint.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(ctx, filepath.Join(dir, "backup")); err != nil {
		t.Fatal(err)
	}
	return db, dir
}

func TestMigrateIdempotent(t *testing.T) {
	db, dir := openTest(t)
	if err := db.Migrate(context.Background(), filepath.Join(dir, "backup")); err != nil {
		t.Fatalf("重复迁移应为空操作: %v", err)
	}
}

// 带稿件与试玩数据重复执行 SQL，验证迁移脚本本身可以重入。
func TestEditorMigrationReplay(t *testing.T) {
	db, _ := openTest(t)
	ctx := t.Context()
	script, err := migrationFS.ReadFile("migrations/0002_work_editor.sql")
	if err != nil {
		t.Fatal(err)
	}
	err = db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
 INSERT INTO works(id,title,created_at,updated_at) VALUES('writer.story','故事',1,1);
 INSERT INTO work_drafts(work_id,path) VALUES('writer.story','drafts/story');
 INSERT INTO work_versions(id,work_id,version,tree_hash,source,manifest,imported_at) VALUES
 ('shelf','writer.story','0.1.0','same','{"type":"local"}','{}',1),
 ('trial','writer.story','0.1.0','same','{"type":"preview"}','{}',2);
 INSERT INTO saves(id,work_id,work_version_id,opening_id,initial_form,settings,created_at,updated_at) VALUES('save','writer.story','trial','start','{}','{}',1,1);
 INSERT INTO trial_saves(save_id,tree_hash) VALUES('save','same');
 DELETE FROM schema_migrations WHERE version=2;`)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, string(script))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var path, hash string
	var versionCount int
	err = db.Read().QueryRowContext(ctx, `SELECT d.path,t.tree_hash,(SELECT count(*) FROM work_versions WHERE work_id=d.work_id) FROM work_drafts d JOIN saves s ON s.work_id=d.work_id JOIN trial_saves t ON t.save_id=s.id WHERE d.work_id='writer.story'`).Scan(&path, &hash, &versionCount)
	if err != nil || path != "drafts/story" || hash != "same" || versionCount != 2 {
		t.Fatalf("重入后读取稿件、试玩与版本：%q %q %d %v", path, hash, versionCount, err)
	}
}

func TestReadPoolIsQueryOnly(t *testing.T) {
	db, _ := openTest(t)
	_, err := db.Read().ExecContext(t.Context(), `INSERT INTO settings (key, value) VALUES ('x', '1')`)
	if err == nil {
		t.Fatal("读连接池不应允许写入")
	}
}

func TestBlobsInlineAndFile(t *testing.T) {
	for _, tc := range []struct {
		name       string
		data       []byte
		inlineType string
	}{
		{"nil 输入", nil, "blob"},
		{"空切片", []byte{}, "blob"},
		{"短文本", []byte("雾港来信"), "blob"},
		{"内联上限", bytes.Repeat([]byte("a"), InlineMax), "blob"},
		{"外部文件", bytes.Repeat([]byte("a"), InlineMax+1), "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, dir := openTest(t)
			ctx := t.Context()
			blobs := NewBlobs(filepath.Join(dir, "blobs"))
			var hash string
			if err := db.Tx(ctx, func(tx *sql.Tx) error {
				var err error
				hash, err = blobs.Put(ctx, tx, tc.data, "")
				return err
			}); err != nil {
				t.Fatal(err)
			}
			var inlineType string
			if err := db.Read().QueryRowContext(ctx, `SELECT typeof(inline) FROM blobs WHERE hash = ?`, hash).Scan(&inlineType); err != nil {
				t.Fatal(err)
			}
			if inlineType != tc.inlineType {
				t.Fatalf("inline 类型为 %s，期望 %s", inlineType, tc.inlineType)
			}
			got, err := blobs.Get(ctx, db.Read(), hash)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || !bytes.Equal(got, tc.data) {
				t.Fatalf("blob %s 未返回已存入的字节内容", hash)
			}
		})
	}
}

func TestFTSTrigram(t *testing.T) {
	db, _ := openTest(t)
	ctx := context.Background()
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO transcript_fts (text, node_id, save_id) VALUES (?, 'n1', 's1')`,
			"他弯腰，从缆绳下抽出一把银色钥匙，锈迹里还有海水的味道。")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.Read().QueryRowContext(t.Context(), `SELECT node_id FROM transcript_fts WHERE transcript_fts MATCH ?`, `"银色钥匙"`).Scan(&id); err != nil {
		t.Fatalf("trigram 中文子串检索失败: %v", err)
	}
}
