package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"strings"
)

// UpgradeSnapshot 仅用于可丢弃的私有副本。先用内置脚本在内存中重建同版结构，
// 比对表、索引、触发器和虚表声明，再允许迁移写入。原目录不参与 SQLite 打开或恢复。
func (db *DB) UpgradeSnapshot(ctx context.Context) error {
	for _, q := range []string{"PRAGMA trusted_schema=OFF", "PRAGMA cell_size_check=ON"} {
		if _, err := db.write.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	all, err := loadMigrations()
	if err != nil {
		return err
	}
	ref, err := sql.Open(sqliteDriver, ":memory:")
	if err != nil {
		return err
	}
	defer func() { _ = ref.Close() }()
	ref.SetMaxOpenConns(1)
	if _, err = ref.ExecContext(ctx, createMigrations); err != nil {
		return err
	}
	base, err := schemaDefinitions(ctx, ref)
	if err != nil {
		return err
	}
	got, err := schemaDefinitions(ctx, db.write)
	if err != nil {
		return err
	}
	if got["schema_migrations"] != base["schema_migrations"] {
		return errors.New("未找到 AINT 的数据库版本记录，请检查 aint.db")
	}
	var version, count int
	if err = db.write.QueryRowContext(ctx, "SELECT max(version),count(*) FROM schema_migrations").Scan(&version, &count); err != nil {
		return fmt.Errorf("读取旧库版本失败：%w", err)
	}
	if version > len(all) {
		return errors.New("旧数据的结构版本比本机更新，请先更新 AINT")
	}
	if version < 1 || count != version {
		return errors.New("旧数据的版本记录不完整")
	}
	for _, step := range all[:version] {
		if _, err = ref.ExecContext(ctx, step.sql); err != nil {
			return err
		}
	}
	want, err := schemaDefinitions(ctx, ref)
	if err != nil {
		return err
	}
	if !maps.Equal(want, got) {
		return errors.New("aint.db 与已发布的 AINT 数据库结构不符，已停止迁移")
	}
	var result string
	if err = db.write.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("旧数据库完整性检查失败，请在旧程序退出后重新复制")
	}
	// 原件仍在用户选择的位置，无需对临时副本再做一次全库备份。
	return db.migrate(ctx, "", false)
}

func schemaDefinitions(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE sql IS NOT NULL AND name NOT GLOB 'sqlite_*'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]string)
	for rows.Next() {
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			return nil, err
		}
		// 早期版本的供应商协议注释不同，SQL 结构相同。保留换行以维持注释边界。
		lines := strings.Split(ddl, "\n")
		for i, line := range lines {
			code, _, _ := strings.Cut(line, "--")
			lines[i] = strings.TrimSpace(code)
		}
		if _, exists := result[name]; exists || len(result) > 512 {
			return nil, errors.New("旧数据库包含异常结构")
		}
		result[name] = strings.Join(lines, "\n")
	}
	return result, rows.Err()
}
