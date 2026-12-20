package transfer

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/wahhheee/aint/internal/provider"
	"github.com/wahhheee/aint/internal/save"
	"github.com/wahhheee/aint/internal/store"
)

// 保持数据库打开以覆盖尚未检查点的 WAL。迁移不能打开原库，也不能以原路径读取稿件。
func TestLegacySnapshots(t *testing.T) {
	ctx := t.Context()
	from := empty(t)
	w, saves := services(t, from)
	id, err := w.CreateDraft(ctx, "旧版渡口")
	check(t, err)
	_, _, err = w.SnapshotDraft(ctx, id, false)
	check(t, err)
	sv, err := saves.Create(ctx, save.CreateParams{WorkID: id})
	check(t, err)
	note := "潮水涨了"
	branch, err := saves.EditMemory(ctx, sv.ID, "/memory/tide.md", &note)
	check(t, err)
	payload := bytes.Repeat([]byte("大图"), 13000)
	check(t, from.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := from.blobs.Put(ctx, tx, payload, "image/png")
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE work_drafts SET path = 'D:\旧电脑\aint-data\drafts\' || substr(path, instr(path,'work-'))`)
		return err
	}))
	check(t, os.WriteFile(filepath.Join(from.root, "secrets.json"), []byte("private"), 0o600))
	wal := from.db.Path() + "-wal"
	before, err := os.ReadFile(wal)
	check(t, err)
	if len(before) == 0 {
		t.Fatal("缺少测试 WAL")
	}
	for _, mode := range []string{"文件夹", "顶层 ZIP", "目录 ZIP"} {
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "pending.aint.zip")
			folder := from.root
			if mode != "文件夹" {
				prefix := ""
				if mode == "目录 ZIP" {
					prefix = "旧电脑/"
				}
				legacyZip(t, out, from.root, prefix)
				folder = ""
			}
			summary, legacy, err := PrepareImport(ctx, out, folder)
			check(t, err)
			if !legacy || summary.Saves != 1 || summary.Drafts != 1 || !summary.InvalidKeys || summary.Keys.Count() != 0 {
				t.Fatalf("预览错误 %+v", summary)
			}
			to := empty(t)
			check(t, to.Replace(ctx, out))
			works, stories := services(t, to)
			d, err := works.OpenDraft(ctx, id)
			check(t, err)
			if len(d.Files) == 0 {
				t.Fatal("稿件为空")
			}
			_, err = stories.Node(ctx, sv.ID, branch.ID)
			check(t, err)
			b, err := to.blobs.Get(ctx, to.db.Read(), store.HashBytes(payload))
			check(t, err)
			if !bytes.Equal(b, payload) {
				t.Fatal("大附件内容变化")
			}
			if _, err = os.Stat(filepath.Join(to.root, "secrets.json")); !os.IsNotExist(err) {
				t.Fatal("不应复制旧密钥")
			}
			after, err := os.ReadFile(wal)
			check(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("迁移改变了原库")
			}
		})
	}
}

func TestLegacyKeySelection(t *testing.T) {
	ctx := t.Context()
	from := empty(t)
	check(t, from.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO providers(id,name,protocol,base_url,secret_ref,created_at) VALUES
			('p','旧模型','anthropic','https://example.invalid','provider:previous',1),
			('env','外部','anthropic','https://example.invalid','env:TEST_TRANSFER',1),
			('other','非模型授权','anthropic','https://example.invalid','github_token',1)`)
		return err
	}))
	t.Setenv("TEST_TRANSFER", "env-value")
	check(t, os.WriteFile(filepath.Join(from.root, "secrets.json"), []byte(`{"provider:previous":"legacy-key","github_token":"private","provider:unused":"unused"}`), 0o600))
	for _, mode := range []string{"文件夹", "ZIP"} {
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "import.zip")
			folder := from.root
			if mode == "ZIP" {
				legacyZip(t, out, from.root, "aint-data/")
				folder = ""
			}
			s, legacy, err := PrepareImport(ctx, out, folder)
			check(t, err)
			if !legacy || s.Keys.Count() != 1 || s.InvalidKeys {
				t.Fatal("应只提供在用模型凭据")
			}
			to := empty(t)
			keys, err := provider.OpenSecrets(filepath.Join(to.root, "secrets.json"))
			check(t, err)
			check(t, keys.Set("provider:p", "old-target"))
			check(t, to.ReplaceWithKeys(ctx, out, keys, Credentials{}))
			readKey := func() string {
				var ref string
				check(t, to.db.Read().QueryRowContext(ctx, "SELECT secret_ref FROM providers WHERE id='p'").Scan(&ref))
				return keys.ModelKey(ref)
			}
			if readKey() != "" {
				t.Fatal("跳过凭据时绑定了来源或目标设备的密钥")
			}
			check(t, to.ReplaceWithKeys(ctx, out, keys, s.Keys))
			if readKey() != "legacy-key" {
				t.Fatal("未恢复旧库密钥")
			}
			s.Keys.entries["p"] = credential{Binding: "different", Value: "untrusted"}
			if err = to.ReplaceWithKeys(ctx, out, keys, s.Keys); err == nil || readKey() != "legacy-key" {
				t.Fatal("凭据与配置不匹配时应保留原库和原密钥")
			}
		})
	}
}

func legacyZip(t *testing.T, dest, src, prefix string) {
	t.Helper()
	f, err := os.Create(dest)
	check(t, err)
	z := zip.NewWriter(f)
	root, err := os.OpenRoot(src)
	check(t, err)
	defer func() { _ = root.Close() }()
	check(t, fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || file == "." {
			return err
		}
		name := prefix + file
		if d.IsDir() {
			_, err = z.Create(name + "/")
			return err
		}
		if d.Name() == "aint.db-shm" {
			return nil
		}
		body, err := root.ReadFile(filepath.FromSlash(file))
		if err != nil {
			return err
		}
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(body)
		return err
	}))
	check(t, z.Close())
	check(t, f.Close())
}

func TestLegacyUpgradeAndRejectUnrecognizedDatabase(t *testing.T) {
	ctx := t.Context()
	source := empty(t)
	w, s := services(t, source)
	id, err := w.CreateDraft(ctx, "旧版故事")
	check(t, err)
	_, _, err = w.SnapshotDraft(ctx, id, false)
	check(t, err)
	sv, err := s.Create(ctx, save.CreateParams{WorkID: id})
	check(t, err)
	// 回到不含编辑器表的已发布 v1 结构，保留已开档的故事。
	check(t, source.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DROP TABLE trial_saves; DROP TABLE work_drafts;
			DROP INDEX idx_work_versions_fixed_hash; DROP INDEX idx_work_versions_preview;
			CREATE UNIQUE INDEX idx_work_versions_hash ON work_versions(work_id, tree_hash) WHERE is_dev = 0;
			DELETE FROM schema_migrations WHERE version=2`)
		return err
	}))
	out := filepath.Join(t.TempDir(), "new.zip")
	summary, _, err := PrepareImport(ctx, out, source.root)
	check(t, err)
	if summary.Drafts != 0 || summary.Saves != 1 {
		t.Fatal(summary)
	}
	dest := empty(t)
	check(t, dest.Replace(ctx, out))
	_, stories := services(t, dest)
	got, _, err := stories.ProgressLine(ctx, sv.ID)
	check(t, err)
	if got.WorkVersionID != sv.WorkVersionID || got.HeadNodeID != sv.HeadNodeID {
		t.Fatal("旧存档位置丢失")
	}
	var version int
	check(t, source.db.Read().QueryRowContext(ctx, "SELECT max(version) FROM schema_migrations").Scan(&version))
	if version != 1 {
		t.Fatal("原库被升级")
	}
	check(t, source.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER foreign_action AFTER INSERT ON schema_migrations BEGIN DELETE FROM saves; END`)
		return err
	}))
	if _, _, err = PrepareImport(ctx, filepath.Join(t.TempDir(), "bad.zip"), source.root); err == nil {
		t.Fatal("不应迁移带有外来触发器的数据库")
	}
}

func TestLegacyArchiveRejectsAmbiguousAndUnsafeSources(t *testing.T) {
	lib := empty(t)
	check(t, lib.db.Close())
	db, err := os.ReadFile(lib.db.Path())
	check(t, err)
	for _, extra := range []string{"other/aint.db", "old/../aint.db", "old/drafts/../../escape", `old\aint.db`, "old/blobs/link"} {
		t.Run(extra, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "pending.zip")
			data, err := os.Create(file)
			check(t, err)
			z := zip.NewWriter(data)
			for _, name := range []string{"old/aint.db", extra} {
				h := &zip.FileHeader{Name: name}
				if name == "old/blobs/link" {
					h.SetMode(os.ModeSymlink | 0o777)
				}
				w, err := z.CreateHeader(h)
				check(t, err)
				_, err = w.Write(db)
				check(t, err)
			}
			check(t, z.Close())
			check(t, data.Close())
			if _, _, err := PrepareImport(t.Context(), file, ""); err == nil {
				t.Fatal("异常旧库被接受")
			}
			entries, err := os.ReadDir(dir)
			check(t, err)
			if len(entries) != 1 || entries[0].Name() != "pending.zip" {
				t.Fatal("出现越界写入或未清理的临时副本")
			}
		})
	}
}
