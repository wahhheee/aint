package work

import (
	"bytes"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wahhheee/aint/examples"
	"github.com/wahhheee/aint/internal/store"
)

func TestDraftValidationAndSaveBoundaries(t *testing.T) {
	s, _ := newTestImporter(t)
	ctx := t.Context()
	id, err := s.CreateDraft(ctx, "校验与保存")
	if err != nil {
		t.Fatal(err)
	}

	read := func(path string) string {
		t.Helper()
		data, err := s.DraftFile(ctx, id, path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	const prompt = "prompts/narrator.md"
	original := read(prompt)
	manifest := read("work.yaml")
	edit := DraftEdit{Path: prompt, Base: store.HashBytes([]byte(original)), Text: "独立的修改"}
	bad := DraftEdit{Path: "work.yaml", Base: store.HashBytes([]byte(manifest)), Text: "invalid: ["}

	files := []DraftEdit{edit, bad}
	report, err := s.InspectDraft(ctx, id, files)
	if err != nil || !report.Report.HasErrors() {
		t.Fatalf("未报告清单错误：%v, %+v", err, report)
	}
	if _, _, err = s.CommitDraft(ctx, id, true, DraftChanges{Files: files, Hash: report.Hash}); err == nil {
		t.Fatal("错误稿件进入了试玩")
	}
	if read(prompt) != original || read("work.yaml") != manifest {
		t.Fatal("校验失败时写入了磁盘")
	}

	if err = s.SaveDraftFiles(ctx, id, []DraftEdit{bad}); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveDraftFiles(ctx, id, files); err == nil || read(prompt) != original {
		t.Fatalf("过期哈希导致部分写入：%v", err)
	}

	bad.Base = store.HashBytes([]byte(bad.Text))
	bad.Text = manifest
	files = []DraftEdit{edit, bad}
	report, err = s.InspectDraft(ctx, id, files)
	if err != nil || report.Report.HasErrors() {
		t.Fatalf("修正的稿件校验失败：%v, %+v", err, report)
	}
	if _, _, err = s.CommitDraft(ctx, id, true, DraftChanges{Files: files, Hash: "expired"}); err == nil || read(prompt) != original {
		t.Fatal("确认期间变更的稿件写入磁盘")
	}

	m, _, err := s.CommitDraft(ctx, id, true, DraftChanges{Files: files, Hash: report.Hash})
	if err != nil || m.TreeHash != report.Hash || read(prompt) != edit.Text || read("work.yaml") != manifest {
		t.Fatalf("确认后磁盘与试玩不一致：%v", err)
	}
}

func TestBuiltinDraftCopy(t *testing.T) {
	s, _ := newTestImporter(t)
	ctx := t.Context()
	s.EnsureBuiltins(ctx, examples.Works())

	const source = "aint.inverted-stars"
	const copyID = "author.stars"
	draft, err := s.OpenDraft(ctx, source)
	if err != nil || !draft.CopyRequired || draft.Directory != "" {
		t.Fatalf("内嵌作品可直接编辑：%+v %v", draft, err)
	}

	if err = s.CopyBuiltinDraft(ctx, source, source); err == nil {
		t.Fatal("副本占用内嵌作品 ID")
	}
	if err = s.CopyBuiltinDraft(ctx, source, copyID); err != nil {
		t.Fatal(err)
	}
	if err = s.CopyBuiltinDraft(ctx, source, copyID); err == nil {
		t.Fatal("覆盖了已有副本")
	}

	tree, err := s.draftSet(ctx, copyID)
	if err != nil {
		t.Fatal(err)
	}
	m, report := Compile(tree)
	if report.HasErrors() || m.Manifest.ID != copyID {
		t.Fatalf("副本清单错误：%+v, %s", report, m.Manifest.ID)
	}

	sourceFS, err := fs.Sub(examples.Works(), "inverted-stars")
	if err != nil {
		t.Fatal(err)
	}
	orig, err := FromFS(sourceFS, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if orig.Len() != tree.Len() {
		t.Fatal("副本文件数有误")
	}
	for _, p := range orig.Paths() {
		if p == "work.yaml" {
			continue
		}
		want, _ := orig.Get(p)
		got, _ := tree.Get(p)
		if !bytes.Equal(want, got) {
			t.Fatalf("副本文件内容不符：%s", p)
		}
	}

	// 预览版已有的内嵌稿件可能包含未入库的创作文件。
	existing, err := s.newDraftDir()
	if err != nil {
		t.Fatal(err)
	}
	if err = extractDraft(existing, orig); err != nil {
		t.Fatal(err)
	}
	if err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO work_drafts(work_id,path) VALUES(?,?)", source, existing)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(filepath.Join(existing, IgnoreFile), []byte("notes.md\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(existing, "notes.md"), []byte("创作笔记"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err = s.CopyBuiltinDraft(ctx, source, "author.draft"); err != nil {
		t.Fatal(err)
	}
	got, err := s.DraftFile(ctx, "author.draft", "notes.md")
	if err != nil || string(got) != "创作笔记" {
		t.Fatalf("创作笔记未保留：%v", err)
	}
}

func TestDraftMoveDirectory(t *testing.T) {
	s, _ := newTestImporter(t)
	ctx := t.Context()
	id, err := s.CreateDraft(ctx, "移动目录")
	if err != nil {
		t.Fatal(err)
	}
	change := func(action, path, to string) error {
		_, err := s.ChangeDraftFile(ctx, id, FileChange{Action: action, Path: path, To: to}, nil)
		return err
	}
	for _, p := range []string{"suite", "suite/part", "target", "target/deep"} {
		if err := change("directory", p, ""); err != nil {
			t.Fatal(err)
		}
	}
	const source = "suite/part/b.md"
	if err := change("create", source, ""); err != nil {
		t.Fatal(err)
	}
	events := make(chan struct{}, 1)
	closeWatcher, err := s.WatchDevelopment(ctx, func(workID string, _ *Report) {
		if workID == id {
			select {
			case events <- struct{}{}:
			default:
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer closeWatcher()
	waitEvent := func() {
		t.Helper()
		select {
		case <-events:
		case <-time.After(8 * time.Second):
			t.Fatal("没有收到稿件重载事件")
		}
	}
	waitEvent()

	buf := []DraftEdit{{Path: source, Base: store.HashBytes(nil), Text: "待保存的内容"}}
	if _, err = s.InspectDraft(ctx, id, buf); err != nil {
		t.Fatal(err)
	}
	if err = change("rename", "suite", "suite/part/suite"); err == nil {
		t.Fatal("目录不能移动到其后代")
	}
	if err = change("rename", "suite", "target/deep/suite"); err != nil {
		t.Fatal(err)
	}

	waitEvent()
	buf[0].Path = "target/deep/" + source
	if err = s.SaveDraftFiles(ctx, id, buf); err != nil {
		t.Fatal(err)
	}
	waitEvent()
	got, err := s.DraftFile(ctx, id, buf[0].Path)
	if err != nil || string(got) != buf[0].Text {
		t.Fatalf("移动后的文件内容不符：%v", err)
	}
}
