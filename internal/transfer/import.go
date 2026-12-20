package transfer

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/provider"
	"github.com/wahhheee/aint/internal/settings"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/work"
)

// restore 必须在独占运行时、建立回退副本后调用。只替换业务表，不导入 SQL 或覆盖本机迁移记录。
// 稿件进入全新的目录，提交后才可见。回滚时可能剩下无引用的内容对象，由常规存储清理回收。
func (l *Library) restore(ctx context.Context, path string, keys *keyChange) error {
	a, err := openArchive(path)
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()
	var dirs []string
	var staged bool
	err = l.db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys=ON"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM work_drafts"); err != nil {
			return err
		}
		for i := len(tables) - 1; i >= 0; i-- {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+tables[i].name); err != nil { //nolint:gosec // 表名只来自内置版本清单
				return err
			}
		}
		for _, t := range tables {
			if err := a.loadRows(ctx, tx, l.blobs, t); err != nil {
				return fmt.Errorf("还原 %s 失败：%w", t.name, err)
			}
		}
		for i, d := range a.Drafts {
			root := filepath.Join(l.root, "drafts")
			if err := os.MkdirAll(root, fsx.DirPerm); err != nil {
				return err
			}
			dir, err := os.MkdirTemp(root, "work-")
			if err != nil {
				return err
			}
			dirs = append(dirs, dir)
			if err := a.unpack(ctx, i, d, dir); err != nil {
				return fmt.Errorf("恢复稿件失败：%w", err)
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO work_drafts(work_id,path) VALUES (?,?)", d.WorkID, dir); err != nil {
				return err
			}
		}
		if err := validate(ctx, tx); err != nil {
			return err
		}
		if err := keys.stage(ctx, tx); err != nil {
			return err
		}
		staged = true
		return nil
	})
	if staged {
		keys.finish(err == nil)
	}
	if err != nil {
		for _, dir := range dirs {
			_ = os.RemoveAll(dir)
		}
	}
	return err
}

func (a *archive) unpack(ctx context.Context, index int, d draft, dir string) error {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	h := d.hasher()
	for _, e := range d.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := work.LocalDraftPath(e.Path)
		if err != nil {
			return err
		}
		// 导出时父目录一定排在子项前。独占创建也拒绝大小写折叠或文件名规范化造成的冲突。
		if e.Directory {
			if err := r.Mkdir(name, fsx.DirPerm); err != nil {
				return err
			}
			continue
		}
		b, err := a.read(draftName(index, e.Path), work.DefaultLimits.MaxFileSize)
		if err != nil {
			return err
		}
		hashDraftFile(h, b)
		f, err := r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fsx.PrivateFilePerm)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		if err == nil {
			err = f.Sync()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	// 早期的 v1 包没有独立的稿件摘要，仍然检查 ZIP 本身的文件长度和 CRC。
	if d.SHA256 != "" && hex.EncodeToString(h.Sum(nil)) != d.SHA256 {
		return errors.New("稿件清单或文件内容校验失败")
	}
	return nil
}

func (a *archive) loadRows(ctx context.Context, tx *sql.Tx, blobs *store.Blobs, t table) error {
	f, err := a.files[t.entry()].Open()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	lines := bufio.NewScanner(io.TeeReader(f, h))
	lines.Buffer(make([]byte, 64<<10), maxRow)
	n := strings.Count(t.columns, ",") + 1
	var stmt *sql.Stmt
	if t.name != "blobs" {
		stmt, err = tx.PrepareContext(ctx, t.insert())
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Close() }()
	}
	count := 0
	for lines.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		args, err := decodeRow(lines.Bytes(), n)
		if err != nil {
			return fmt.Errorf("第 %d 行：%w", count+1, err)
		}
		switch t.name {
		case "blobs":
			if err := a.restoreBlob(ctx, tx, blobs, args); err != nil {
				return err
			}
			count++
			continue
		case "providers":
			// 即使目标机早有同 ID 的供应商，也不能把原密钥交给包内指定的服务器。
			args = append(args, "provider:"+ids.New())
		case "work_files":
			path, _ := args[1].(string)
			if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:\x00") {
				return errors.New("作品文件路径无效")
			}
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("第 %d 行：%w", count+1, err)
		}
		count++
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if expected := a.Tables[t.name]; count != expected.Rows || hex.EncodeToString(h.Sum(nil)) != expected.SHA256 {
		return errors.New("记录数量或内容校验失败")
	}
	return nil
}

// 整数先以十进制解析，避免经过浮点数时丢失用量流水主键等 int64 字段的低位。
func decodeRow(line []byte, n int) ([]any, error) {
	var cells []jsonx.Value
	if jsonx.Unmarshal(line, &cells) != nil || len(cells) != n {
		return nil, errors.New("列数或记录格式错误")
	}
	args := make([]any, n, n+1)
	for i, c := range cells {
		switch c.Kind() {
		case 'n':
		case '"':
			var s string
			if err := jsonx.Unmarshal(c, &s); err != nil {
				return nil, err
			}
			args[i] = s
		case '0':
			if strings.ContainsAny(string(c), ".Ee") {
				v, err := strconv.ParseFloat(string(c), 64)
				if err != nil {
					return nil, err
				}
				args[i] = v
			} else {
				v, err := strconv.ParseInt(string(c), 10, 64)
				if err != nil {
					return nil, err
				}
				args[i] = v
			}
		default:
			return nil, errors.New("只接受文本、数字或空值")
		}
	}
	return args, nil
}

func (a *archive) restoreBlob(ctx context.Context, tx *sql.Tx, blobs *store.Blobs, args []any) error {
	hash, _ := args[0].(string)
	size, ok := args[1].(int64)
	mime, _ := args[2].(string)
	stamp, hasTime := args[3].(int64)
	if !store.ValidHash(hash) || !ok || !hasTime || size < 0 || size > maxBlob {
		return errors.New("无效的内容对象")
	}
	name := blobName(hash)
	b, err := a.read(name, size)
	if err != nil {
		return err
	}
	delete(a.files, name)
	if int64(len(b)) != size {
		return errors.New("内容对象长度不符")
	}
	return blobs.Restore(ctx, tx, b, mime, hash, stamp)
}

// 迁移脚本中的外键无法完整表达跨版本的树关系。破损的父链会让时间线遍历无法终止。
func validate(ctx context.Context, tx *sql.Tx) error {
	checks := []struct{ problem, query string }{
		{"数据包缺少关联记录", `SELECT 1 FROM pragma_foreign_key_check`},
		{"稿件来源错误", `SELECT 1 FROM work_drafts d LEFT JOIN works w ON d.work_id=w.id WHERE w.id IS NULL`},
		{"作品版本不存在", `SELECT 1 FROM works w LEFT JOIN work_versions v ON v.id=w.latest_version_id AND w.id=v.work_id
		WHERE w.latest_version_id IS NOT NULL AND v.id IS NULL`},
		{"作品文件大小不符", `SELECT 1 FROM work_files f JOIN blobs b ON f.blob_hash=b.hash WHERE f.size<>b.size`},
		{"附件大小不符", `SELECT 1 FROM uploads u JOIN blobs b ON u.hash=b.hash WHERE u.size<>b.size OR u.width<=0 OR u.height<=0`},
		{"存档没有有效的当前节点", `SELECT 1 FROM saves s LEFT JOIN nodes n ON n.id=s.head_node_id AND n.save_id=s.id
		WHERE n.id IS NULL OR n.work_version_id<>s.work_version_id`},
		{"存档分支或版本无效", `SELECT 1 FROM nodes n JOIN saves s ON n.save_id=s.id
		LEFT JOIN nodes p ON n.parent_id=p.id
		LEFT JOIN work_versions v ON v.id=n.work_version_id AND v.work_id=s.work_id
		WHERE v.id IS NULL OR typeof(n.depth)<>'integer' OR n.depth<0 OR
		(n.parent_id IS NOT NULL AND (p.id IS NULL OR n.depth<>p.depth+1 OR p.save_id<>n.save_id OR n.kind='root')) OR
		(n.parent_id IS NULL AND (n.depth<>0 OR n.kind<>'root'))`},
		{"存档缺少状态或正文", `SELECT 1 FROM nodes WHERE state_hash NOT IN (SELECT hash FROM blobs)
		OR memory_hash NOT IN (SELECT hash FROM blobs) OR messages NOT IN (SELECT hash FROM blobs)
		OR display NOT IN (SELECT hash FROM blobs) OR epoch_block NOT IN (SELECT hash FROM blobs)`},
		{"原文索引缺少节点", `SELECT 1 FROM transcript_fts f LEFT JOIN nodes n ON n.id=f.node_id AND n.save_id=f.save_id WHERE n.id IS NULL`},
		{"存档设置无效", `SELECT 1 FROM saves WHERE NOT json_valid(initial_form) OR NOT json_valid(settings)`},
		{"全局设置无效", `SELECT 1 FROM settings WHERE key='app' AND json_type(value)<>'object'`},
		{"作品信息无效", `SELECT 1 FROM work_versions WHERE NOT json_valid(manifest) OR NOT json_valid(source)`},
	}
	for _, c := range checks {
		var broken bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS("+c.query+")").Scan(&broken); err != nil {
			return err
		}
		if broken {
			return errors.New(c.problem)
		}
	}
	// 即使压缩包被修改，也不允许更改本机监听范围或恢复外部目录链接。
	if _, err := tx.ExecContext(ctx, `UPDATE settings SET value=json_remove(value,'$.listen') WHERE key='app'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE work_versions SET source=json_remove(source,'$.path') WHERE json_type(source,'$.path') IS NOT NULL`); err != nil {
		return err
	}
	config, err := settings.Read(ctx, tx)
	if err != nil {
		return err
	}
	if err := config.Validate(); err != nil {
		return err
	}
	return provider.ValidateStored(ctx, tx)
}
