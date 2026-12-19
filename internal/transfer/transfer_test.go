package transfer

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/save"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/tmpl"
	"github.com/wahhheee/aint/internal/work"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func empty(t *testing.T) *Library {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "aint.db"))
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	check(t, db.Migrate(t.Context(), filepath.Join(dir, "backup")))
	return New(db)
}

func services(t *testing.T, l *Library) (*work.Service, *save.Service) {
	w := work.NewService(l.db, l.blobs)
	engine := tmpl.New()
	t.Cleanup(engine.Close)
	return w, save.NewService(l.db, l.blobs, w, engine)
}

func TestMoveLibraryAndUndo(t *testing.T) {
	ctx := t.Context()
	from, to := empty(t), empty(t)
	w, s := services(t, from)
	workID, err := w.CreateDraft(ctx, "灯塔")
	check(t, err)
	_, _, err = w.SnapshotDraft(ctx, workID, false)
	check(t, err)
	sv, err := s.Create(ctx, save.CreateParams{WorkID: workID})
	check(t, err)
	note := "分支记忆"
	branch, err := s.EditMemory(ctx, sv.ID, "/memory/branch.md", &note)
	check(t, err)
	parent, err := s.Node(ctx, sv.ID, sv.HeadNodeID)
	check(t, err)
	turn, err := s.CommitTurn(ctx, save.TurnCommit{
		SaveID: sv.ID, Parent: parent, TurnNo: 1, Status: save.StatusCommitted,
		WorkVersionID: sv.WorkVersionID, StateHash: parent.StateHash, MemoryHash: parent.MemoryHash,
		Display: []save.DisplayItem{{T: "text", Markup: "夜航的灯塔"}}, PlainText: "夜航的灯塔",
	})
	check(t, err)
	// 覆盖外置对象、精确的 64 位用量主键和不可迁移的本地设置。
	const usageID = int64(9007199254740993)
	payload := bytes.Repeat([]byte("附件"), 20000)
	check(t, from.db.Tx(ctx, func(tx *sql.Tx) error {
		hash, err := from.blobs.Put(ctx, tx, payload, "image/png")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO uploads VALUES(?, 'image/png', 2, 2, ?, 10)", hash, len(payload)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO usage_log(id, call_kind,model_id,created_at) VALUES(?, 'turn','test',1)", usageID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO providers(id,name,protocol,base_url,secret_ref,created_at)
			VALUES('p','演示','anthropic','https://example.invalid','env:NEVER_EXPORT',1)`); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO settings VALUES('app','{"listen":"0.0.0.0","theme":"dark"}')`)
		return err
	}))
	check(t, os.WriteFile(filepath.Join(from.root, "secrets.json"), []byte("NEVER_EXPORT"), 0o600))
	archivePath := filepath.Join(t.TempDir(), "move.aint.zip")
	check(t, from.Export(ctx, archivePath))
	a, err := openArchive(archivePath)
	check(t, err)
	for _, f := range a.File {
		data, err := a.read(f.Name, 1<<20)
		check(t, err)
		if bytes.Contains(data, []byte("NEVER_EXPORT")) || bytes.Contains(data, []byte("0.0.0.0")) {
			t.Fatalf("本机配置出现在 %s", f.Name)
		}
	}
	check(t, a.Close())
	old, _ := services(t, to)
	oldID, err := old.CreateDraft(ctx, "手机上的稿件")
	check(t, err)
	check(t, to.Replace(ctx, archivePath))
	works, saves := services(t, to)
	draft, err := works.OpenDraft(ctx, workID)
	check(t, err)
	rel, err := filepath.Rel(to.root, draft.Directory)
	check(t, err)
	if !filepath.IsLocal(rel) || len(draft.Files) == 0 {
		t.Fatal("稿件未迁移到新数据目录")
	}
	current, line, err := saves.ProgressLine(ctx, sv.ID)
	check(t, err)
	if current.HeadNodeID != turn.ID || current.WorkVersionID != sv.WorkVersionID || line[len(line)-1].ID != turn.ID {
		t.Fatal("存档位置或作品版本变化")
	}
	if _, err = saves.Node(ctx, sv.ID, branch.ID); err != nil {
		t.Fatal("丢失旁支", err)
	}
	var node, ref, theme string
	var id int64
	check(t, to.db.Read().QueryRowContext(ctx, `SELECT node_id FROM transcript_fts WHERE transcript_fts MATCH '夜航的灯塔'`).Scan(&node))
	check(t, to.db.Read().QueryRowContext(ctx, `SELECT secret_ref FROM providers WHERE id='p'`).Scan(&ref))
	check(t, to.db.Read().QueryRowContext(ctx, `SELECT id FROM usage_log`).Scan(&id))
	check(t, to.db.Read().QueryRowContext(ctx, `SELECT json_extract(value,'$.theme') FROM settings WHERE key='app'`).Scan(&theme))
	got, err := to.blobs.Get(ctx, to.db.Read(), store.HashBytes(payload))
	check(t, err)
	if !bytes.Equal(payload, got) || id != usageID || node != turn.ID || theme != "dark" || !strings.HasPrefix(ref, "provider:") || ref == "provider:p" {
		t.Fatal("附件、正文索引、密钥引用或设置迁移失败")
	}
	backup, err := to.Previous()
	check(t, err)
	check(t, to.Replace(ctx, backup))
	reverted, _ := services(t, to)
	if _, err := reverted.OpenDraft(ctx, oldID); err != nil {
		t.Fatal("未能撤销导入", err)
	}
	redo, err := to.Previous()
	check(t, err)
	check(t, to.Replace(ctx, redo))
	_, saves = services(t, to)
	if _, _, err := saves.ProgressLine(ctx, sv.ID); err != nil {
		t.Fatal("重新恢复后无法读取存档", err)
	}
	dirs, err := os.ReadDir(filepath.Join(to.root, "drafts"))
	check(t, err)
	if len(dirs) != 1 {
		t.Fatalf("来回恢复后残留了 %d 个额外的稿件目录", len(dirs)-1)
	}
}

func TestPortableDraftAndUntrackedFiles(t *testing.T) {
	ctx := t.Context()
	lib := empty(t)
	w, _ := services(t, lib)
	id, err := w.CreateDraft(ctx, "可移动稿件")
	check(t, err)
	d, err := w.OpenDraft(ctx, id)
	check(t, err)
	// 模拟把旧 Windows 便携版连同数据库一起复制到其他路径。原目录可能仍在使用。
	old := `D:\AINT\aint-data\drafts\` + filepath.Base(d.Directory)
	check(t, lib.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE work_drafts SET path=? WHERE work_id=?", old, id)
		return err
	}))
	got, err := w.OpenDraft(ctx, id)
	check(t, err)
	if got.Directory != d.Directory {
		t.Fatal("移动数据目录后仍然访问原来的绝对路径")
	}
	hidden := filepath.Join(d.Directory, ".git")
	check(t, os.WriteFile(hidden, []byte("gitdir: elsewhere"), 0o600))
	pack := filepath.Join(t.TempDir(), "move.aint.zip")
	check(t, lib.Export(ctx, pack))
	check(t, lib.Replace(ctx, pack))
	for _, name := range []string{hidden, filepath.Join(d.Directory, "work.yaml")} {
		if _, err := os.Stat(name); err != nil {
			t.Fatalf("目录含有未备份的内容，须保留整个旧稿件：%v", err)
		}
	}
}

// 在有正常 CRC 的新 ZIP 内篡改一处内容，检查导入是否在事务内拒绝损坏或越界的输入。
func modified(t *testing.T, source string, edit func(string, []byte) (string, []byte)) string {
	t.Helper()
	src, err := openArchive(source)
	check(t, err)
	defer func() { _ = src.Close() }()
	dest := filepath.Join(t.TempDir(), "changed.aint.zip")
	out, err := os.Create(dest)
	check(t, err)
	z := zip.NewWriter(out)
	for _, f := range src.File {
		data, err := src.read(f.Name, 1<<20)
		check(t, err)
		name, data := edit(f.Name, data)
		w, err := z.Create(name)
		check(t, err)
		_, err = io.Copy(w, bytes.NewReader(data))
		check(t, err)
	}
	check(t, z.Close())
	check(t, out.Close())
	return dest
}

func TestRejectedImportPreservesLibrary(t *testing.T) {
	ctx := t.Context()
	from, to := empty(t), empty(t)
	w, _ := services(t, from)
	id, err := w.CreateDraft(ctx, "来源")
	check(t, err)
	_, _, err = w.SnapshotDraft(ctx, id, false)
	check(t, err)
	archivePath := filepath.Join(t.TempDir(), "source.zip")
	check(t, from.Export(ctx, archivePath))
	dest, _ := services(t, to)
	keep, err := dest.CreateDraft(ctx, "本地稿件")
	check(t, err)
	// 用没有稿件摘要的初版包完成一次导入，建立一份真正可恢复的撤销记录。
	early := modified(t, archivePath, func(name string, data []byte) (string, []byte) {
		if name == "manifest.json" {
			var m manifest
			check(t, jsonx.Unmarshal(data, &m))
			m.Drafts[0].SHA256 = ""
			data = jsonx.MustMarshal(m)
		}
		return name, data
	})
	check(t, to.Replace(ctx, early))
	backup, err := to.Previous()
	check(t, err)
	for _, kind := range []string{"未知版本", "越界文件", "稿件越界", "对象被改写", "数据行被改写", "稿件被改写"} {
		t.Run(kind, func(t *testing.T) {
			bad := modified(t, archivePath, func(name string, data []byte) (string, []byte) {
				switch {
				case kind == "越界文件" && strings.HasPrefix(name, "drafts/"):
					name = "../" + name
				case kind == "对象被改写" && strings.HasPrefix(name, "blobs/") && len(data) > 0:
					data[0] ^= 1
				case kind == "稿件被改写" && name == "drafts/0/work.yaml":
					data = append(data, '#')
				case kind == "数据行被改写" && name == "tables/works.jsonl":
					data = append([]byte(" "), data...)
				case name == "manifest.json":
					var m manifest
					check(t, jsonx.Unmarshal(data, &m))
					if kind == "未知版本" {
						m.Version++
					}
					if kind == "稿件越界" {
						m.Drafts[0].Entries[0].Path = "../secrets.json"
					}
					data = jsonx.MustMarshal(m)
				}
				return name, data
			})
			if err := to.Replace(ctx, bad); err == nil {
				t.Fatal("接受了无效数据包")
			}
			if _, err := dest.OpenDraft(ctx, id); err != nil {
				t.Fatal("破坏了现有数据库", err)
			}
			if prev, err := to.Previous(); err != nil || prev != backup {
				t.Fatal("失败的尝试不能占用撤销记录")
			}
		})
	}
	check(t, to.Replace(ctx, backup))
	if _, err := dest.OpenDraft(ctx, keep); err != nil {
		t.Fatal("未能恢复原来的本地稿件", err)
	}
}
