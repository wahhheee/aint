package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wahhheee/aint/internal/pkg/fsx"
)

// ErrInUse 表示目录正由另一个运行时或离线维护命令持有。
var ErrInUse = errors.New("此数据目录正在使用中，请先关闭另一个 AINT 实例")

// LockData 由系统在句柄关闭或进程终止时释放。锁文件保留在原位，避免删除和打开之间出现两个锁。
func LockData(dirs Dirs) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dirs.Root, ".aint.lock"), os.O_CREATE|os.O_RDWR, fsx.PrivateFilePerm)
	if err != nil {
		return nil, fmt.Errorf("打开数据目录锁失败: %w", err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
