package work

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/parser"

	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/store"
)

// CopyBuiltinDraft 复制整套作品文件并修改清单的顶层 id。已有稿件优先作为副本来源。
func (s *Service) CopyBuiltinDraft(ctx context.Context, source, id string) error {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()

	if _, ok := s.builtinIDs.Load(source); !ok {
		return errs.Invalid("请选择内嵌作品")
	}
	if !reWorkID.MatchString(id) {
		return errs.Invalid("作品 ID 需要 3–64 个小写字母、数字、点或连字符，并以字母或数字开头")
	}
	if _, ok := s.builtinIDs.Load(id); ok {
		return errs.Conflict("请使用不同于内嵌作品的新 ID")
	}

	row, err := s.draftRow(ctx, source)
	if err != nil {
		return err
	}
	dir, err := s.newDraftDir()
	if err != nil {
		return err
	}

	err = s.copyDraftFiles(ctx, row, dir)
	if err == nil {
		err = setCopyID(dir, id)
	}

	if err == nil {
		err = s.db.Tx(ctx, func(tx *sql.Tx) error {
			now := store.NowMillis()
			result, err := tx.ExecContext(ctx,
				`INSERT INTO works(id,title,created_at,updated_at) VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING`,
				id, row.Title, now, now,
			)
			if err != nil {
				return err
			}

			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				return errs.Conflict("作品 ID %s 已被占用，请换一个", id)
			}

			_, err = tx.ExecContext(ctx, `INSERT INTO work_drafts(work_id,path) VALUES(?,?)`, id, dir)
			return err
		})
	}

	if err != nil {
		_ = os.RemoveAll(dir)
	}
	return err
}

// 已有稿件的副本包含作者在 .aintignore 中排除的工作文件和空目录。
func (s *Service) copyDraftFiles(ctx context.Context, row workRow, dir string) error {
	source, err := s.draftDirectory(row)
	if err != nil {
		return err
	}
	if source == "" {
		set, err := s.FileSet(ctx, row.ID, row.LatestVersionID)
		if err != nil {
			return err
		}
		return extractDraft(dir, set)
	}

	src, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	dst, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()

	entries, err := DraftEntries(src)
	if err != nil {
		return err
	}

	var size int64
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(entry.Path)
		if entry.Directory {
			if err := dst.Mkdir(name, fsx.DirPerm); err != nil {
				return err
			}
			continue
		}

		data, err := ReadDraftFile(src, name)
		if err != nil {
			return err
		}
		size += int64(len(data))
		if size > DefaultLimits.MaxTotal {
			return errs.Invalid("稿件超出作品总大小上限")
		}
		if err := writeDraftFile(dst, name, data, false); err != nil {
			return err
		}
	}
	return nil
}

func setCopyID(dir, id string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	const manifest = "work.yaml"
	data, err := ReadDraftFile(root, manifest)
	if err != nil {
		return err
	}
	doc, err := parser.ParseBytes(data, parser.ParseComments)
	if err != nil {
		return errs.Invalid("无法读取作品清单：%v", err)
	}

	field, err := yaml.PathString("$.id")
	if err != nil {
		return err
	}
	if _, err = field.FilterFile(doc); err != nil {
		return errs.Invalid("作品清单缺少可替换的顶层 id：%v", err)
	}
	if err = field.ReplaceWithReader(doc, strings.NewReader(strconv.Quote(id))); err != nil {
		return errs.Invalid("无法替换作品 ID：%v", err)
	}

	return writeDraftFile(root, manifest, []byte(doc.String()), true)
}
