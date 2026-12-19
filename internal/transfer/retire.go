package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

// 只回收刚刚退出数据库的托管目录。用户可能直接用外部工具编辑其中的文件，
// 逐项核对刚落盘的备份，遇到链接、被忽略的文件或内容变化时保留整个目录。
func (a *archive) retireDrafts(ctx context.Context, dirs map[string]string) {
	for i, draft := range a.Drafts {
		if ctx.Err() != nil {
			return
		}
		if err := a.retire(ctx, i, dirs[draft.WorkID]); err != nil {
			slog.Warn("保留导入前的稿件目录", "work_id", draft.WorkID, "err", err)
		}
	}
}

var errDraftChanged = errors.New("本机目录与备份不同")

func (a *archive) retire(ctx context.Context, index int, dir string) error {
	for _, p := range []string{filepath.Dir(dir), dir} {
		if info, err := os.Lstat(p); err != nil || !info.IsDir() {
			return errDraftChanged
		}
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	// Windows 在目录句柄打开期间不允许删除该目录。
	if err := errors.Join(a.removeFiles(ctx, index, r), r.Close()); err != nil {
		return err
	}
	return os.Remove(dir)
}

func (a *archive) removeFiles(ctx context.Context, index int, r *os.Root) error {
	entries := a.Drafts[index].Entries
	files := make([]fs.FileInfo, 0, len(entries))
	err := fs.WalkDir(r.FS(), ".", func(name string, item fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if ctx.Err() != nil || len(files) >= len(entries) {
			return errDraftChanged
		}
		e := entries[len(files)]
		info, err := item.Info()
		if err != nil || e.Path != name || e.Directory != info.IsDir() {
			return errDraftChanged
		}
		if !e.Directory {
			z := a.files[draftName(index, name)]
			if !info.Mode().IsRegular() || z == nil || info.Size() < 0 || info.Size() != z.FileInfo().Size() {
				return errDraftChanged
			}
			f, err := r.Open(filepath.FromSlash(name))
			if err != nil {
				return err
			}
			defer f.Close()
			b, err := z.Open()
			if err != nil {
				return err
			}
			defer func() { _ = b.Close() }()
			local, backup := sha256.New(), sha256.New()
			if _, err := io.Copy(local, io.LimitReader(f, info.Size()+1)); err != nil {
				return err
			}
			if _, err := io.Copy(backup, io.LimitReader(b, info.Size()+1)); err != nil {
				return err
			}
			if !bytes.Equal(local.Sum(nil), backup.Sum(nil)) {
				return errDraftChanged
			}
		}
		files = append(files, info)
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) != len(entries) || ctx.Err() != nil {
		return errDraftChanged
	}
	// 自底向上只移除核对过的条目，不递归删除。并发创建的文件会阻止父目录被移除。
	for i := len(files) - 1; i >= 0; i-- {
		name := filepath.FromSlash(entries[i].Path)
		info, err := r.Lstat(name)
		if err != nil || !os.SameFile(info, files[i]) || !info.IsDir() && !info.ModTime().Equal(files[i].ModTime()) {
			return errDraftChanged
		}
		if err := r.Remove(name); err != nil {
			return err
		}
	}
	return nil
}
