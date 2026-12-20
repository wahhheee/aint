package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/pkg/zipx"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/work"
)

var errLegacyMissing = errors.New("没有找到 aint.db。请选择旧版 aint-data 文件夹，或直接压缩该文件夹得到的 ZIP")

// PrepareImport 只在应用私有暂存区写入。staged 是已经固定的输入流，或文件夹导入的目标。
// 无论来源，确认号最终只指向标准数据包，确认和撤销时都无需再读取外部文件。
func PrepareImport(ctx context.Context, staged, folder string) (Summary, bool, error) {
	var a *archive
	if folder == "" {
		var err error
		a, err = openZIP(staged)
		if err != nil {
			return Summary{}, false, err
		}
		defer func() {
			if a != nil {
				_ = a.Close()
			}
		}()
		for _, f := range a.File {
			if f.Name == "manifest.json" {
				if err := a.inspect(); err != nil {
					return Summary{}, false, err
				}
				return a.summary(), false, nil
			}
		}
	}

	dir := staged + ".legacy"
	if err := os.MkdirAll(filepath.Dir(dir), fsx.DirPerm); err != nil {
		return Summary{}, false, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Summary{}, false, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dst, err := os.OpenRoot(dir)
	if err != nil {
		return Summary{}, false, err
	}
	defer func() { _ = dst.Close() }()
	s := snapshot{dst: dst, left: MaxArchive, buf: make([]byte, 128<<10)}
	if a != nil {
		if err = s.extract(ctx, a); err != nil {
			return Summary{}, false, err
		}
		// Android 的文件选择器可能只返回不可定位的流。解包完成后就释放暂存的原始 ZIP。
		_ = a.Close()
		a = nil
		if err = os.Remove(staged); err != nil {
			return Summary{}, false, err
		}
	} else if err = s.copyFolder(ctx, folder); err != nil {
		return Summary{}, false, err
	}
	if err = s.convertSnapshot(ctx, dir, staged); err != nil {
		return Summary{}, false, fmt.Errorf("无法迁移旧版数据，请确认旧程序已退出且文件完整：%w", err)
	}
	summary, err := Inspect(staged)
	summary.Keys = s.keys
	summary.InvalidKeys = s.invalid
	return summary, true, err
}

func (s *snapshot) convertSnapshot(ctx context.Context, dir, staged string) error {
	db, err := store.Open(ctx, filepath.Join(dir, "aint.db"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.UpgradeSnapshot(ctx); err != nil {
		return err
	}
	if len(s.local) > 0 {
		s.keys, _, err = collectCredentials(ctx, db.Read(), func(ref string) string { return s.local[ref] })
		if err != nil {
			return err
		}
	}
	return New(db).Export(ctx, staged)
}

type snapshot struct {
	local   map[string]string
	invalid bool
	keys    Credentials
	dst     *os.Root
	left    int64
	count   int
	buf     []byte
}

// 旧备份、日志、缓存和派生的共享内存文件都不参与迁移。
// WAL 中可能有最后一次已经提交但还没有写回主库的存档。
func needed(name string) bool {
	head, _, _ := strings.Cut(name, "/")
	return name == "aint.db" || name == "aint.db-wal" || name == "secrets.json" || head == "blobs" || head == "drafts"
}

func (s *snapshot) copyFolder(ctx context.Context, folder string) error {
	src, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	info, err := src.Lstat("aint.db")
	if err != nil || !info.Mode().IsRegular() {
		return errLegacyMissing
	}
	before, err := src.Lstat("aint.db-wal")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	err = fs.WalkDir(src.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if !needed(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		meta, err := entry.Info()
		if err != nil {
			return err
		}
		return s.copyEntry(ctx, name, meta, func() (io.ReadCloser, error) { return src.Open(filepath.FromSlash(name)) })
	})
	if err != nil {
		return err
	}
	for name, old := range map[string]fs.FileInfo{"aint.db": info, "aint.db-wal": before} {
		now, err := src.Lstat(name)
		if old == nil && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || old == nil || !os.SameFile(old, now) || old.Size() != now.Size() || !old.ModTime().Equal(now.ModTime()) {
			return errors.New("复制期间旧库发生变化，请关闭旧程序后再试")
		}
	}
	return nil
}

func (s *snapshot) extract(ctx context.Context, a *archive) error {
	// 文件管理器可能把 aint-data 自身或其内容放到 ZIP 根部。只接受一个确定的数据库。
	prefix := ""
	found := false
	names := make([]string, len(a.File))
	for i, f := range a.File {
		name, err := zipx.Name(f)
		if err != nil {
			return err
		}
		name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
		name = strings.TrimSuffix(name, "/")
		if name == "" && f.FileInfo().IsDir() {
			continue
		}
		if !fs.ValidPath(name) || strings.ContainsAny(name, ":\x00") || !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return errors.New("旧版 ZIP 中含有链接或不安全的路径")
		}
		names[i] = name
		if name == "aint.db" || strings.HasSuffix(name, "/aint.db") && strings.Count(name, "/") == 1 {
			if found {
				return errors.New("ZIP 中含有多个 aint.db，请只选择一个数据目录")
			}
			found = true
			prefix = strings.TrimSuffix(name, "aint.db")
		}
	}
	if !found {
		return errLegacyMissing
	}
	for i, f := range a.File {
		name, ok := strings.CutPrefix(names[i], prefix)
		if !ok || !needed(name) {
			continue
		}
		if f.Flags&1 != 0 || f.UncompressedSize64 > MaxArchive {
			return errors.New("旧版 ZIP 文件过大或已加密，请先在本机解压")
		}
		if err := s.copyEntry(ctx, name, f.FileInfo(), f.Open); err != nil {
			return err
		}
	}
	return nil
}

func (s *snapshot) copyEntry(ctx context.Context, name string, info fs.FileInfo, open func() (io.ReadCloser, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.count++
	if s.count > maxEntries || strings.Count(name, "/") > work.DefaultLimits.MaxDepth+2 {
		return errors.New("旧版数据的文件过多或目录过深")
	}
	if name == "secrets.json" {
		// 损坏或重复的密钥文件不影响作品恢复。只在内存中解析，预览时由用户选择。
		if s.local != nil || s.invalid || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxCredentials {
			s.invalid = true
			s.local = nil
			return nil
		}
		r, err := open()
		if err == nil {
			defer func() { _ = r.Close() }()
			b, readErr := io.ReadAll(io.LimitReader(r, maxCredentials+1))
			if readErr == nil && int64(len(b)) == info.Size() && jsonx.Unmarshal(b, &s.local) == nil && s.local != nil {
				return nil
			}
		}
		s.invalid = true
		s.local = nil
		return nil
	}
	local, err := filepath.Localize(name)
	if err != nil || strings.ContainsAny(name, ":\\\x00") {
		return errors.New("旧版数据中有无效的路径")
	}
	if info.IsDir() && name != "aint.db" && name != "aint.db-wal" {
		return s.dst.MkdirAll(local, fsx.DirPerm)
	}
	if !info.Mode().IsRegular() {
		return errors.New("旧版数据中不能包含链接或特殊文件")
	}
	size := info.Size()
	if name == "aint.db" && size < 100 {
		return errors.New("旧版 aint.db 为空或不完整")
	}
	if size < 0 || size > s.left || strings.HasPrefix(name, "blobs/") && size > maxBlob ||
		strings.HasPrefix(name, "drafts/") && size > work.DefaultLimits.MaxFileSize {
		return errors.New("旧版数据超出导入大小限制")
	}
	s.left -= size
	if err = s.dst.MkdirAll(filepath.Dir(local), fsx.DirPerm); err != nil {
		return err
	}
	r, err := open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	w, err := s.dst.OpenFile(local, os.O_CREATE|os.O_WRONLY|os.O_EXCL, fsx.PrivateFilePerm)
	if err != nil {
		return fmt.Errorf("无法暂存 %s，请检查重复文件和可用空间：%w", name, err)
	}
	n, copyErr := io.CopyBuffer(w, io.LimitReader(r, size+1), s.buf)
	if err = errors.Join(copyErr, w.Close()); err != nil {
		return fmt.Errorf("复制 %s 失败：%w", name, err)
	}
	if n != size {
		return fmt.Errorf("文件长度有变化：%s，请先关闭旧程序", name)
	}
	return nil
}
