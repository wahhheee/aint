package work

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/store"
)

// Draft 描述编辑器打开的作品目录。文件内容按需读取。
type Draft struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Directory    string       `json:"directory"`
	Development  bool         `json:"development"`
	CopyRequired bool         `json:"copy_required,omitzero"`
	Files        []DraftEntry `json:"files"`
}

type DraftEntry struct {
	Path      string `json:"path"`
	Directory bool   `json:"directory,omitzero"`
}

// newDraftDir 使用独立目录标识，重新导入同一作品也不会覆盖磁盘上的稿件。
func (s *Service) newDraftDir() (string, error) {
	base := filepath.Join(filepath.Dir(s.db.Path()), "drafts")
	if err := os.MkdirAll(base, fsx.DirPerm); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "work-")
}

func (s *Service) CreateDraft(ctx context.Context, title string) (string, error) {
	dir, err := s.newDraftDir()
	if err != nil {
		return "", err
	}
	id, err := InitDirectory(dir, title)
	if err == nil {
		err = s.db.Tx(ctx, func(tx *sql.Tx) error {
			now := store.NowMillis()
			_, e := tx.ExecContext(ctx, `INSERT INTO works(id,title,created_at,updated_at) VALUES(?,?,?,?)`, id, strings.TrimSpace(title), now, now)
			if e == nil {
				_, e = tx.ExecContext(ctx, `INSERT INTO work_drafts(work_id,path) VALUES(?,?)`, id, dir)
			}
			return e
		})
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return id, nil
}

func (s *Service) draftRow(ctx context.Context, id string) (workRow, error) {
	w, err := getWork(ctx, s.db.Read(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return w, errs.NotFound("作品不存在")
	}
	return w, err
}

// ManagedDraftDir 将旧版记下的绝对路径还原到当前数据目录。即使原件仍在，复制出来的
// 便携版也只编辑自己的副本。外部开发目录由 works.dev_path 单独管理。
func ManagedDraftDir(dataDir, stored string) (string, error) {
	parts := strings.Split(strings.ReplaceAll(stored, "\\", "/"), "/")
	base := parts[len(parts)-1]
	id, ok := strings.CutPrefix(base, "work-")
	if len(parts) < 2 || parts[len(parts)-2] != "drafts" || !ok || id == "" || strings.Trim(id, "0123456789") != "" {
		return "", errs.Invalid("无法定位稿件目录，请检查数据目录中的 drafts 文件夹")
	}
	return filepath.Join(dataDir, "drafts", base), nil
}

func (s *Service) draftDirectory(w workRow) (string, error) {
	if w.DevPath != "" {
		return w.DevPath, nil
	}
	if w.DraftPath == "" {
		return "", nil
	}
	return ManagedDraftDir(filepath.Dir(s.db.Path()), w.DraftPath)
}

func (s *Service) openDraftRoot(ctx context.Context, id string) (*os.Root, error) {
	if _, builtin := s.builtinIDs.Load(id); builtin {
		return nil, errs.Conflict("请先使用新作品 ID 另存内嵌作品")
	}
	w, err := s.draftRow(ctx, id)
	if err != nil {
		return nil, err
	}
	dir, err := s.draftDirectory(w)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, errs.NotFound("请先打开作品编辑器")
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errs.Invalid("无法打开创作目录：%v", err)
	}
	return r, nil
}

func (s *Service) OpenDraft(ctx context.Context, id string) (*Draft, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	w, err := s.draftRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, builtin := s.builtinIDs.Load(id); builtin {
		return &Draft{ID: id, Title: w.Title, CopyRequired: true}, nil
	}
	dir, err := s.draftDirectory(w)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		set, err := s.FileSet(ctx, id, w.LatestVersionID)
		if err != nil {
			return nil, err
		}
		dir, err = s.newDraftDir()
		if err != nil {
			return nil, err
		}
		err = extractDraft(dir, set)
		if err == nil {
			err = s.db.Tx(ctx, func(tx *sql.Tx) error {
				result, e := tx.ExecContext(ctx, `INSERT INTO work_drafts(path,work_id) SELECT ?,id FROM works WHERE id=? AND dev_path IS NULL`, dir, id)
				if e != nil {
					return e
				}
				n, e := result.RowsAffected()
				if e == nil && n != 1 {
					return errs.Conflict("作品目录已变化，请重新打开")
				}
				return e
			})
		}
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errs.Invalid("无法打开创作目录：%v", err)
	}
	defer func() { _ = r.Close() }()
	entries, err := DraftEntries(r)
	if err != nil {
		return nil, err
	}
	return &Draft{ID: id, Title: w.Title, Directory: dir, Development: dir == w.DevPath, Files: entries}, nil
}

func extractDraft(dir string, set *FileSet) error {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	for _, p := range set.Paths() {
		name, err := LocalDraftPath(p)
		if err != nil {
			return err
		}
		if err = r.MkdirAll(filepath.Dir(name), fsx.DirPerm); err != nil {
			return err
		}
		data, _ := set.Get(p)
		f, err := r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fsx.PrivateFilePerm)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		end := f.Close()
		if err != nil {
			return err
		}
		if end != nil {
			return end
		}
	}
	return nil
}

func (s *Service) draftSet(ctx context.Context, id string) (*FileSet, error) {
	r, err := s.openDraftRoot(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return fromDirectory(r.FS(), DefaultLimits, ".")
}

func (s *Service) compileDraft(id string, set *FileSet) (*Model, *Report) {
	m, rep := s.compile(set)
	if m.Manifest.ID != "" && m.Manifest.ID != id {
		rep.Errorf(CodeManifest, "work.yaml", 0, "将 id 恢复为 "+id, "当前 id 为 %q，此稿件属于 %q", m.Manifest.ID, id)
	}
	return m, rep
}

// SnapshotDraft 在同一文件集上校验与入库。试玩版本独立于书架选中的版本。
func (s *Service) SnapshotDraft(ctx context.Context, id string, trial bool) (*Model, *ImportResult, error) {
	return s.CommitDraft(ctx, id, trial, DraftChanges{})
}

func (s *Service) CommitDraft(ctx context.Context, id string, trial bool, changes DraftChanges) (*Model, *ImportResult, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()

	set, err := s.projectDraft(ctx, id, changes.Files)
	if err != nil {
		return nil, nil, err
	}
	m, rep := s.compileDraft(id, set)
	if rep.HasErrors() {
		return nil, nil, errs.New(errs.CodeWorkInvalid, "请先处理稿件中的错误").WithDetails(rep)
	}
	if (changes.Hash != "" || len(changes.Files) > 0) && changes.Hash != m.TreeHash {
		return nil, nil, errs.Conflict("确认期间稿件已变化，请重新检查")
	}

	if err := s.saveDraftChanges(ctx, id, changes.Files); err != nil {
		return nil, nil, err
	}
	if !trial {
		res, err := s.importFixed(ctx, set, Source{Type: "local"}, m, rep)
		return m, res, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	v := versionRow{
		WorkID:     id,
		Version:    m.Manifest.Version,
		TreeHash:   m.TreeHash,
		Manifest:   m.Manifest,
		Source:     Source{Type: "preview"},
		Report:     *rep,
		ImportedAt: store.NowMillis(),
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		var hash string
		e := tx.QueryRowContext(ctx, `SELECT id,tree_hash FROM work_versions WHERE work_id=? AND json_extract(source,'$.type')='preview'`, id).Scan(&v.ID, &hash)
		created := errors.Is(e, sql.ErrNoRows)
		switch {
		case created:
			v.ID = ids.New()
		case e != nil:
			return e
		case hash == m.TreeHash:
			return nil
		}
		return s.writeMutableVersion(ctx, tx, v, set, created)
	})
	if err != nil {
		return nil, nil, err
	}
	m.WorkID, m.VersionID, m.IsDev, m.IsPreview = id, v.ID, true, true
	s.cache.Put(v.ID, m)
	return m, &ImportResult{WorkID: id, VersionID: v.ID, Report: rep}, nil
}

// DraftEntries 让编辑器和迁移包使用同一份稿件目录规则，不遍历链接或工具生成的目录。
func DraftEntries(r *os.Root) ([]DraftEntry, error) {
	list := []DraftEntry{}
	err := fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if _, err := LocalDraftPath(p); err != nil || !d.IsDir() && !d.Type().IsRegular() {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if len(list) >= DefaultLimits.MaxEntries() {
			return errs.Invalid("目录条目过多")
		}
		list = append(list, DraftEntry{Path: p, Directory: d.IsDir()})
		return nil
	})
	return list, err
}

// DraftInspection 只返回补全与定位需要的元数据，正文由单文件接口读取。
type DraftInspection struct {
	Report   *Report       `json:"report"`
	Narrator string        `json:"narrator"`
	Openings []OpeningConf `json:"openings"`
	Docs     []DraftDoc    `json:"docs"`
	Hash     string        `json:"hash"`
}

type DraftDoc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (s *Service) InspectDraft(ctx context.Context, id string, files []DraftEdit) (*DraftInspection, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()

	set, err := s.projectDraft(ctx, id, files)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Code == errs.CodeWorkInvalid {
			rep := &Report{}
			rep.Errorf(CodeManifest, "", 0, "", "%s", e.Message)
			return &DraftInspection{Report: rep}, nil
		}
		return nil, err
	}

	m, rep := s.compileDraft(id, set)
	d := &DraftInspection{
		Report:   rep,
		Hash:     m.TreeHash,
		Narrator: m.Manifest.Narrator.Instructions,
		Openings: nonNil(m.Manifest.Openings),
		Docs:     []DraftDoc{},
	}
	for _, doc := range m.Docs {
		if !doc.IsIndex {
			d.Docs = append(d.Docs, DraftDoc{doc.ID, doc.Title})
		}
	}
	return d, nil
}
