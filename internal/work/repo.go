package work

import (
	"context"
	"database/sql"
	"errors"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/store"
)

// 本文件集中作品相关的 SQL。表结构见 store/migrations。

type versionRow struct {
	ID         string
	WorkID     string
	Version    string
	TreeHash   string
	IsDev      bool
	Source     Source
	Manifest   Manifest
	Report     Report
	ImportedAt int64
}

// findVersionByHash 按文件树哈希查找已导入的版本。开发版本不参与去重（D-37）。
func findVersionByHash(ctx context.Context, q store.Querier, workID, treeHash string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM work_versions WHERE work_id = ? AND tree_hash = ? AND is_dev = 0 AND json_extract(source, '$.type') <> 'preview'`,
		workID, treeHash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func upsertWork(ctx context.Context, q store.Querier, id, title, latestVersionID string) error {
	now := store.NowMillis()
	_, err := q.ExecContext(ctx, `
		INSERT INTO works (id, title, latest_version_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET title = excluded.title, latest_version_id = excluded.latest_version_id,
		                               updated_at = excluded.updated_at`,
		id, title, latestVersionID, now, now)
	return err
}

func insertVersion(ctx context.Context, q store.Querier, v versionRow) error {
	src, err := jsonx.Marshal(v.Source)
	if err != nil {
		return err
	}
	mf, err := jsonx.Marshal(v.Manifest)
	if err != nil {
		return err
	}
	rep, err := jsonx.Marshal(v.Report)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO work_versions (id, work_id, version, tree_hash, is_dev, source, manifest, report, imported_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.WorkID, v.Version, v.TreeHash, v.IsDev, string(src), string(mf), string(rep), v.ImportedAt)
	return err
}

func insertFile(ctx context.Context, q store.Querier, versionID, path, blobHash string, size int) error {
	_, err := q.ExecContext(ctx, `INSERT INTO work_files (version_id, path, blob_hash, size) VALUES (?, ?, ?, ?)`,
		versionID, path, blobHash, size)
	return err
}

const versionColumns = `v.id, v.work_id, v.version, v.tree_hash, v.is_dev, v.source, v.manifest, COALESCE(v.report, '{}'), v.imported_at`

func scanVersion(sc interface{ Scan(...any) error }) (versionRow, error) {
	var v versionRow
	var src, mf, rep string
	if err := sc.Scan(&v.ID, &v.WorkID, &v.Version, &v.TreeHash, &v.IsDev, &src, &mf, &rep, &v.ImportedAt); err != nil {
		return v, err
	}
	return decodeVersion(v, src, mf, rep)
}

func decodeVersion(v versionRow, src, mf, rep string) (versionRow, error) {
	if err := jsonx.Unmarshal([]byte(src), &v.Source); err != nil {
		return v, err
	}
	if err := jsonx.Unmarshal([]byte(mf), &v.Manifest); err != nil {
		return v, err
	}
	if err := jsonx.Unmarshal([]byte(rep), &v.Report); err != nil {
		return v, err
	}
	return v, nil
}

func getVersion(ctx context.Context, q store.Querier, versionID string) (versionRow, error) {
	return scanVersion(q.QueryRowContext(ctx, `SELECT `+versionColumns+` FROM work_versions v WHERE v.id = ?`, versionID))
}

func listVersions(ctx context.Context, q store.Querier, workID string) ([]versionRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+versionColumns+` FROM work_versions v WHERE v.work_id = ? AND json_extract(v.source,'$.type') <> 'preview' ORDER BY v.imported_at DESC`, workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []versionRow
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type workRow struct {
	Title, DraftPath, DevPath string
	ID                        string
	LatestVersionID           string
	SaveCount                 int
	UpdatedAt                 int64
}

const workColumns = `w.id, w.title, COALESCE((SELECT path FROM work_drafts WHERE work_id=w.id), ''), COALESCE(w.dev_path, ''), COALESCE(w.latest_version_id, ''), w.updated_at,
       (SELECT COUNT(*) FROM saves s WHERE s.work_id = w.id AND NOT EXISTS (SELECT 1 FROM trial_saves WHERE save_id=s.id))`

type shelfRow struct {
	work      workRow
	latest    versionRow
	coverHash string
}

// 一次读取书架、最新版本和按路径声明的封面。无书架版本的稿件也必须保留。
func listWorks(ctx context.Context, q store.Querier) ([]shelfRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+workColumns+`,
           COALESCE(v.version,''), COALESCE(v.tree_hash,''), COALESCE(v.is_dev,0),
           COALESCE(v.source,''), COALESCE(v.manifest,''), COALESCE(v.report,'{}'),
           COALESCE(v.imported_at,0), COALESCE(f.blob_hash,'')
        FROM works w LEFT JOIN work_versions v ON v.id=w.latest_version_id AND v.work_id=w.id
        LEFT JOIN work_files f ON f.version_id=v.id AND f.path=json_extract(v.manifest,'$.cover')
        ORDER BY w.updated_at DESC, w.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []shelfRow
	for rows.Next() {
		var w workRow
		var v versionRow
		var src, mf, rep, cover string
		if err := rows.Scan(&w.ID, &w.Title, &w.DraftPath, &w.DevPath, &w.LatestVersionID, &w.UpdatedAt, &w.SaveCount,
			&v.Version, &v.TreeHash, &v.IsDev, &src, &mf, &rep, &v.ImportedAt, &cover); err != nil {
			return nil, err
		}
		if w.LatestVersionID != "" {
			v.ID, v.WorkID = w.LatestVersionID, w.ID
			v, err = decodeVersion(v, src, mf, rep)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, shelfRow{work: w, latest: v, coverHash: cover})
	}
	return out, rows.Err()
}

// deleteWorkWithSaves 在同一事务内清除原文索引、存档和作品；节点与版本文件级联删除，blob 交给 GC。
func deleteWorkWithSaves(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM transcript_fts WHERE save_id IN (SELECT id FROM saves WHERE work_id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM saves WHERE work_id = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM works WHERE id = ?`, id)
	return err
}

func getWork(ctx context.Context, q store.Querier, id string) (workRow, error) {
	var r workRow
	err := q.QueryRowContext(ctx, `SELECT `+workColumns+` FROM works w WHERE w.id = ?`, id).Scan(&r.ID, &r.Title, &r.DraftPath, &r.DevPath, &r.LatestVersionID, &r.UpdatedAt, &r.SaveCount)
	return r, err
}

type fileRow struct {
	Path     string
	BlobHash string
}

func versionFiles(ctx context.Context, q store.Querier, versionID string) ([]fileRow, error) {
	return scanFiles(q.QueryContext(ctx, `SELECT path, blob_hash FROM work_files WHERE version_id = ? ORDER BY path`, versionID))
}

func assetFiles(ctx context.Context, q store.Querier, versionID string) ([]fileRow, error) {
	return scanFiles(q.QueryContext(ctx, `SELECT path, blob_hash FROM work_files
      WHERE version_id=? AND (path='assets.yaml' OR path GLOB 'assets/*') ORDER BY path`, versionID))
}

func scanFiles(rows *sql.Rows, err error) ([]fileRow, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fileRow
	for rows.Next() {
		var f fileRow
		if err := rows.Scan(&f.Path, &f.BlobHash); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func workFileHash(ctx context.Context, q store.Querier, versionID, path string) (string, error) {
	var hash string
	err := q.QueryRowContext(ctx, `SELECT blob_hash FROM work_files WHERE version_id=? AND path=?`, versionID, path).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}
