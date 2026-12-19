package transfer

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/work"
)

type Library struct {
	db    *store.DB
	root  string
	blobs *store.Blobs
}

func New(db *store.DB) *Library {
	root := filepath.Dir(db.Path())
	return &Library{db: db, root: root, blobs: store.NewBlobs(filepath.Join(root, "blobs"))}
}

// Export 由调用方暂停编辑和存储清理。整个数据库共用一个 WAL 快照，输出先落同目录临时文件。
func (l *Library) Export(ctx context.Context, path string) error {
	return l.export(ctx, path, nil)
}

func (l *Library) export(ctx context.Context, path string, dirs map[string]string) error {
	return fsx.WriteAtomic(path, fsx.PrivateFilePerm, func(w io.Writer) error {
		return l.write(ctx, w, dirs)
	})
}

// Write 直接写到宿主提供的流，Android 文档提供方可能只提供一条不可寻址的管道。
func (l *Library) Write(ctx context.Context, w io.Writer) error {
	return l.write(ctx, w, nil)
}

func (l *Library) write(ctx context.Context, w io.Writer, dirs map[string]string) error {
	tx, err := l.db.Read().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	out := &exporter{zip: zip.NewWriter(w), meta: manifest{
		Format: "aint", Version: Version, CreatedAt: store.NowMillis(), Tables: make(map[string]digest),
	}}
	for _, t := range tables {
		if err := out.table(ctx, tx, t); err != nil {
			return fmt.Errorf("导出 %s 失败：%w", t.name, err)
		}
	}
	if err := out.blobs(ctx, tx, l.blobs); err != nil {
		return err
	}
	if err := out.drafts(ctx, tx, l.root, dirs); err != nil {
		return err
	}
	data, err := jsonx.Marshal(out.meta)
	if err != nil {
		return err
	}
	if len(data) > maxManifest {
		return errors.New("稿件清单过大")
	}
	if err := out.file("manifest.json", data); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return out.zip.Close()
}

type exporter struct {
	zip   *zip.Writer
	meta  manifest
	size  int64
	count int
}

func (e *exporter) entry(name string) (io.Writer, error) {
	e.count++
	if e.count > maxEntries {
		return nil, errors.New("文件数量超过数据包上限")
	}
	return e.zip.Create(name)
}

func (e *exporter) account(n int) error {
	e.size += int64(n)
	if e.size > MaxArchive {
		return errors.New("数据总量超过 8 GiB")
	}
	return nil
}

func (e *exporter) file(name string, data []byte) error {
	if err := e.account(len(data)); err != nil {
		return err
	}
	w, err := e.entry(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func (e *exporter) table(ctx context.Context, tx *sql.Tx, t table) error {
	w, err := e.entry(t.entry())
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, t.selectRows())
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]any, strings.Count(t.columns, ",")+1)
	dst := make([]any, len(values))
	for i := range values {
		dst[i] = &values[i]
	}
	h := sha256.New()
	stream := io.MultiWriter(w, h)
	var count int
	for rows.Next() {
		if err := rows.Scan(dst...); err != nil {
			return err
		}
		line, err := jsonx.Marshal(values)
		if err != nil {
			return err
		}
		if len(line)+1 >= maxRow {
			return errors.New("单条记录过大")
		}
		if err := e.account(len(line) + 1); err != nil {
			return err
		}
		if _, err := stream.Write(append(line, '\n')); err != nil {
			return err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	e.meta.Tables[t.name] = digest{Rows: count, SHA256: hex.EncodeToString(h.Sum(nil))}
	return nil
}

func (e *exporter) blobs(ctx context.Context, tx *sql.Tx, blobs *store.Blobs) error {
	rows, err := tx.QueryContext(ctx, "SELECT hash,size FROM blobs")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		var size int64
		if err := rows.Scan(&hash, &size); err != nil {
			return err
		}
		if size < 0 || size > maxBlob {
			return fmt.Errorf("对象大小超出限制：%s", hash)
		}
		b, err := blobs.Get(ctx, tx, hash)
		if err != nil {
			return err
		}
		if int64(len(b)) != size || store.HashBytes(b) != hash {
			return fmt.Errorf("本机数据校验失败：%s", hash)
		}
		if err := e.file(blobName(hash), b); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (e *exporter) drafts(ctx context.Context, tx *sql.Tx, root string, dirs map[string]string) error {
	rows, err := tx.QueryContext(ctx, "SELECT work_id,path FROM work_drafts ORDER BY work_id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return err
		}
		dir, err := work.ManagedDraftDir(root, path)
		if err != nil {
			return err
		}
		if err := e.draft(ctx, id, dir); err != nil {
			return fmt.Errorf("导出稿件 %s 失败：%w", id, err)
		}
		if dirs != nil {
			dirs[id] = dir
		}
	}
	return rows.Err()
}

func (e *exporter) draft(ctx context.Context, id, dir string) error {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	entries, err := work.DraftEntries(r)
	if err != nil {
		return err
	}
	d := draft{WorkID: id, Entries: entries}
	h := d.hasher()
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Directory {
			continue
		}
		local, err := work.LocalDraftPath(entry.Path)
		if err != nil {
			return err
		}
		b, err := work.ReadDraftFile(r, local)
		if err != nil {
			return err
		}
		hashDraftFile(h, b)
		if err := e.file(draftName(len(e.meta.Drafts), entry.Path), b); err != nil {
			return err
		}
	}
	d.SHA256 = hex.EncodeToString(h.Sum(nil))
	e.meta.Drafts = append(e.meta.Drafts, d)
	return nil
}
