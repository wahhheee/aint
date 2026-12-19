package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/transfer"
)

// Document 的流只能由系统文件选择器提供。网页只能交回一次性确认号或作品版本标识。
type Document struct {
	Action string
	Value  string
	Input  io.Reader
	Output io.Writer
}

type preview struct {
	Token   string           `json:"token"`
	Summary transfer.Summary `json:"summary"`
}

func (n *Native) stagingPath() string { return filepath.Join(n.Dirs.Tmp, "pending.aint.zip") }

func (n *Native) clearStaging() {
	_ = os.Remove(n.stagingPath())
	// 系统在复制过程中终止进程时，WriteAtomic 的清理回调可能没有执行。
	files, _ := os.ReadDir(n.Dirs.Tmp)
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".tmp-pending.aint.zip-") && file.Type().IsRegular() {
			_ = os.Remove(filepath.Join(n.Dirs.Tmp, file.Name()))
		}
	}
	n.pending = ""
}

// 浏览器上传会在读取正文期间占用资料库。给普通操作留出完成时间，慢连接不能让
// 导出一直卡在系统选择器里，也不能占着文件锁阻止应用退出。
func (n *Native) lockForExport(ctx context.Context) error {
	if n.gate.TryLock() {
		return nil
	}
	retry := time.NewTicker(25 * time.Millisecond)
	defer retry.Stop()
	timeout := time.NewTimer(time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("仍有请求正在处理，请等待完成或关闭 Web 服务后重试")
		case <-retry.C:
			if n.gate.TryLock() {
				return nil
			}
		}
	}
}

func (n *Native) Document(ctx context.Context, d Document) (string, error) {
	if !n.documents.TryLock() {
		return "", errors.New("请等待上一次文件操作完成")
	}
	defer n.documents.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if d.Action == "discard" {
		if d.Value == n.pending {
			n.clearStaging()
		}
		return "", nil
	}

	if d.Action == "restore" {
		if d.Value == "" || d.Value != n.pending {
			return "", errors.New("预览已失效，请重新选择数据包")
		}
		// 先断开网络，再等在途调用退出。慢速上传和事件订阅不能阻止恢复或跨到新库。
		n.StopWeb()
	}
	// 文件选择和预览不影响读取。导入和导出独占业务请求，避免稿件与数据库来自两个时刻。
	switch d.Action {
	case "backup":
		if err := n.lockForExport(ctx); err != nil {
			return "", err
		}
		defer n.gate.Unlock()
	case "restore":
		n.gate.Lock()
		defer n.gate.Unlock()
	default:
		n.gate.RLock()
		defer n.gate.RUnlock()
	}
	if n.svc == nil {
		return "", errors.New("运行时已关闭")
	}
	lib := transfer.New(n.db)
	switch d.Action {
	case "backup":
		if d.Output == nil {
			return "", errors.New("未选择导出位置")
		}
		if err := n.svc.api.Runtime.RequireIdle(); err != nil {
			return "", err
		}
		return "ok", lib.Write(ctx, d.Output)
	case "download":
		workID, versionID, ok := strings.Cut(d.Value, "/")
		if !ok || !ids.Valid(versionID) || d.Output == nil {
			return "", errors.New("作品版本无效")
		}
		return "ok", n.svc.api.Works.Export(ctx, workID, versionID, d.Output)
	case "rollback":
		path, err := lib.Previous()
		if err != nil {
			return "", err
		}
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return n.preview(ctx, f)
	case "preview":
		if d.Input == nil {
			return "", errors.New("未选择数据包")
		}
		return n.preview(ctx, d.Input)
	case "restore":
		// 确认号只使用一次，包括当前存在生成任务、无法取得独占访问权的情况。
		defer n.clearStaging()
		if err := n.svc.api.Runtime.RequireIdle(); err != nil {
			return "", err
		}
		// 完成后重建运行时，丢弃旧模型连接、作品编译缓存、事件游标和存档会话。
		// 即使恢复失败，也应重新打开原有数据库。
		err := n.stop()
		if err == nil {
			err = lib.Replace(ctx, n.stagingPath())
		}
		if startErr := n.start(); startErr != nil {
			return "", errors.Join(err, fmt.Errorf("重新打开数据库失败，请重启应用：%w", startErr))
		}
		return "ok", err
	default:
		return "", errors.New("未知的文件操作")
	}
}

// preview 在应用私有目录固定选中的内容，确认时不重新打开可能变化的系统文档。
func (n *Native) preview(ctx context.Context, src io.Reader) (string, error) {
	n.clearStaging()
	path := n.stagingPath()
	err := fsx.WriteAtomic(path, fsx.PrivateFilePerm, func(w io.Writer) error {
		size, err := io.Copy(w, io.LimitReader(src, transfer.MaxFileSize+1))
		if err != nil {
			return err
		}
		if size > transfer.MaxFileSize {
			return errors.New("数据包过大")
		}
		return ctx.Err()
	})
	if err != nil {
		return "", err
	}
	s, err := transfer.Inspect(path)
	if err != nil {
		n.clearStaging()
		return "", err
	}
	n.pending = ids.New()
	return string(jsonx.MustMarshal(preview{Token: n.pending, Summary: s})), nil
}
