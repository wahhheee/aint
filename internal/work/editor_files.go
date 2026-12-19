package work

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/store"
)

// LocalDraftPath 接受文件树显示的相对路径。每次实际访问再经 os.Root 限制在目录内。
func LocalDraftPath(p string) (string, error) {
	if !fs.ValidPath(p) || p == "." || strings.ContainsAny(p, "\\:") || alwaysIgnoredPath(p) || strings.Count(p, "/") >= DefaultLimits.MaxDepth {
		return "", errs.Invalid("作品路径不合法：%q", p)
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.HasPrefix(part, ".aint-tmp-") {
			return "", errs.Invalid("文件名已保留")
		}
	}
	name, err := filepath.Localize(p)
	if err != nil {
		return "", errs.Invalid("文件名不适用于当前系统：%s", p)
	}
	return name, nil
}

// checkDraftParents 拒绝通过目录别名访问文件树中排除的链接与隐藏目录。
func checkDraftParents(r *os.Root, name string) error {
	for parent := filepath.Dir(name); parent != "."; parent = filepath.Dir(parent) {
		info, err := r.Lstat(parent)
		if err != nil {
			return errs.Invalid("无法访问作品子目录：%s", parent)
		}
		if !info.IsDir() {
			return errs.Invalid("作品子目录不能使用符号链接：%s", parent)
		}
	}
	return nil
}

// ReadDraftFile 在已打开的稿件目录中读取 LocalDraftPath 返回的本地文件名。
func ReadDraftFile(r *os.Root, name string) ([]byte, error) {
	if err := checkDraftParents(r, name); err != nil {
		return nil, err
	}
	info, err := r.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > DefaultLimits.MaxFileSize {
		return nil, errs.Invalid("只能读取大小在作品限制内的普通文件")
	}
	f, err := r.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, DefaultLimits.MaxFileSize+1))
	if int64(len(b)) > DefaultLimits.MaxFileSize {
		return nil, errs.Invalid("文件过大")
	}
	return b, err
}

func (s *Service) DraftFile(ctx context.Context, id, p string) ([]byte, error) {
	name, err := LocalDraftPath(p)
	if err != nil {
		return nil, err
	}
	r, err := s.openDraftRoot(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	b, err := ReadDraftFile(r, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errs.NotFound("文件不存在：%s", p)
	}
	return b, err
}

type FileChange struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	To     string `json:"to,omitzero"`
}

func (s *Service) ChangeDraftFile(ctx context.Context, id string, c FileChange, upload []byte) (string, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	name, err := LocalDraftPath(c.Path)
	if err != nil {
		return "", err
	}
	r, err := s.openDraftRoot(ctx, id)
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	if err := checkDraftParents(r, name); err != nil {
		return "", err
	}
	switch c.Action {
	case "directory":
		err = r.Mkdir(name, fsx.DirPerm)
	case "delete":
		err = r.Remove(name)
	case "rename":
		err = s.renameDraftEntry(ctx, r, name, c)
	case "upload", "create":
		if int64(len(upload)) > DefaultLimits.MaxFileSize {
			return "", errs.Invalid("文件过大")
		}
		err = writeDraftFile(r, name, upload, false)
		if err == nil {
			return store.HashBytes(upload), nil
		}
	default:
		return "", errs.Invalid("未知的文件操作")
	}
	if err != nil {
		if e, ok := errs.As(err); ok {
			return "", e
		}
		return "", errs.Invalid("操作 %s 失败：%v", c.Path, err)
	}
	return "", nil
}

func (s *Service) renameDraftEntry(ctx context.Context, r *os.Root, name string, change FileChange) error {
	if change.To == change.Path || strings.HasPrefix(change.To, change.Path+"/") {
		return errs.Invalid("请选择源路径之外的目标位置")
	}
	dst, err := LocalDraftPath(change.To)
	if err != nil {
		return err
	}
	if err = checkDraftParents(r, dst); err != nil {
		return err
	}
	if _, err = r.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		return errs.Conflict("目标路径已存在或不可访问")
	}

	info, err := r.Lstat(name)
	if err != nil {
		return err
	}
	rename := func() error { return r.Rename(name, dst) }
	if info.IsDir() {
		return s.moveDirectory(ctx, filepath.Join(r.Name(), name), rename)
	}
	return rename()
}

func writeDraftFile(r *os.Root, name string, data []byte, replace bool) error {
	target := name
	if replace {
		target = filepath.Join(filepath.Dir(name), ".aint-tmp-"+ids.New())
	}
	f, err := r.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fsx.PrivateFilePerm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil && replace {
		err = r.Rename(target, name)
	}
	if err != nil {
		_ = r.Remove(target)
	}
	return err
}

// DraftReferences 定位作品文本中仍写着旧路径的行，包括未通过校验的文件。
func (s *Service) DraftReferences(ctx context.Context, id, old string) ([]Issue, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if _, err := LocalDraftPath(old); err != nil {
		return nil, err
	}
	set, err := s.draftSet(ctx, id)
	if err != nil {
		return nil, err
	}
	found := []Issue{}
	for _, p := range set.Paths() {
		if !textExts[strings.ToLower(filepath.Ext(p))] {
			continue
		}
		b, _ := set.Get(p)
		lineNo := 0
		for line := range strings.SplitSeq(string(b), "\n") {
			lineNo++
			if strings.Contains(line, old) {
				found = append(found, Issue{Level: LevelInfo, Path: p, Line: lineNo, Message: strings.TrimSpace(line)})
			}
		}
	}
	return found, nil
}
