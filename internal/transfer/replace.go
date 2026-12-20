package transfer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/provider"
)

func (l *Library) backupDir() string {
	return filepath.Join(l.root, "backup", "transfer")
}

func (l *Library) copies() ([]string, error) {
	dir := l.backupDir()
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var paths []string
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".aint.zip")
		if ok && ids.Valid(id) && f.Type().IsRegular() {
			paths = append(paths, filepath.Join(dir, f.Name()))
		}
	}
	return paths, nil
}

// Previous 返回最近一次替换之前的副本。文件名是按时间排序的 UUID v7。
func (l *Library) Previous() (string, error) {
	paths, err := l.copies()
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New("本机还没有导入前的备份")
	}
	return paths[len(paths)-1], nil
}

// Replace 每次导入（包括恢复上次备份）都先完整保存当前数据。
// 没有足够空间时直接失败。只在事务成功后轮换本包创建的旧副本。
func (l *Library) Replace(ctx context.Context, path string) error {
	return l.ReplaceWithKeys(ctx, path, nil, Credentials{})
}

func (l *Library) ReplaceWithKeys(ctx context.Context, path string, secrets *provider.Secrets, incoming Credentials) error {
	if secrets == nil && incoming.Count() != 0 {
		return errors.New("未打开本机密钥文件")
	}
	if _, err := Inspect(path); err != nil {
		return err
	}
	old, err := l.copies()
	if err != nil {
		return err
	}
	backup := filepath.Join(l.backupDir(), ids.New()+".aint.zip")
	dirs := make(map[string]string)
	if err := l.export(ctx, backup, dirs); err != nil {
		return fmt.Errorf("无法备份当前数据，已取消导入：%w", err)
	}
	snapshot, err := openArchive(backup)
	if err != nil {
		_ = os.Remove(backup)
		return fmt.Errorf("无法重新读取本机备份，已取消导入：%w", err)
	}
	keys, err := l.prepareKeys(ctx, secrets, incoming, backup, old)
	if err == nil {
		err = l.restore(ctx, path, keys)
	}
	if err != nil {
		_ = snapshot.Close()
		_ = os.Remove(backup)
		return err
	}
	snapshot.retireDrafts(ctx, dirs)
	_ = snapshot.Close()
	for _, name := range old {
		if err := os.Remove(name); err != nil {
			slog.Warn("无法轮换旧的导入备份", "err", err)
		}
	}
	return nil
}
