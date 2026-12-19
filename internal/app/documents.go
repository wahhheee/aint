package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/ids"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/server"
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

// 手机备份在打开文档选择器之前验证密码。选择文件期间只保留单次凭证，
// 切换资料库、修改密码或离开太久后需要重新验证。
type backupPermit struct {
	token   string
	until   time.Time
	changed <-chan struct{}
}

func (p backupPermit) valid(value string) bool {
	if p.token == "" || p.token != value || !time.Now().Before(p.until) {
		return false
	}
	select {
	case <-p.changed:
		return false
	default:
		return true
	}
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

func (n *Native) authorized(r *http.Request) bool {
	return n.svc != nil && n.svc.access.Valid(server.SessionToken(r))
}

func (n *Native) Authorized(r *http.Request) bool {
	n.gate.RLock()
	defer n.gate.RUnlock()
	return n.authorized(r)
}

func (n *Native) Document(r *http.Request, d Document) (string, error) {
	if !n.documents.TryLock() {
		return "", errors.New("请等待上一次文件操作完成")
	}
	defer n.documents.Unlock()
	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if d.Action == "discard" {
		if d.Value == n.pending {
			n.clearStaging()
		}
		return "", nil
	}

	// 文件选择和预览不影响读取。导入和导出独占业务请求，避免稿件与数据库来自两个时刻。
	rescue := d.Action == "rescue" || d.Action == "prepareRescue"
	if d.Action == "restore" || d.Action == "backup" || rescue {
		n.gate.Lock()
		defer n.gate.Unlock()
	} else {
		n.gate.RLock()
		defer n.gate.RUnlock()
	}
	if rescue {
		// 仅限手机原生备份页的单次导出。即便界面已登录，此入口也要独立验证。
		if !n.opts.Sandboxed || n.svc == nil {
			return "", errors.New("不支持此备份方式")
		}
		permit := n.permit
		n.permit = backupPermit{}
		if d.Action == "prepareRescue" {
			if err := n.svc.access.VerifyLocal(d.Value); err != nil {
				return "", err
			}
			n.permit = backupPermit{token: ids.New(), until: time.Now().Add(5 * time.Minute), changed: n.svc.access.Changed()}
			return n.permit.token, nil
		}
		if !permit.valid(d.Value) {
			return "", errors.New("备份确认已失效，请重新验证")
		}
	} else if !n.authorized(r) {
		return "", errors.New("请先解锁 AINT")
	}
	lib := transfer.New(n.db)
	switch d.Action {
	case "backup", "rescue":
		if d.Output == nil {
			return "", errors.New("未选择导出位置")
		}
		if err := n.svc.runtime.RequireIdle(); err != nil {
			return "", err
		}
		return "ok", lib.Write(ctx, d.Output)
	case "download":
		workID, versionID, ok := strings.Cut(d.Value, "/")
		if !ok || !ids.Valid(versionID) || d.Output == nil {
			return "", errors.New("作品版本无效")
		}
		return "ok", n.svc.works.Export(ctx, workID, versionID, d.Output)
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
		if d.Value == "" || d.Value != n.pending {
			return "", errors.New("预览已失效，请重新选择数据包")
		}
		// 确认号只使用一次，包括当前存在生成任务、无法取得独占访问权的情况。
		defer n.clearStaging()
		if err := n.svc.runtime.RequireIdle(); err != nil {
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
