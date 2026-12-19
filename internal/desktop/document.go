package desktop

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/pkg/fsx"
)

func (p *pipe) document(ctx context.Context, h header) (string, error) {
	r := p.endpoint.Session(ctx)
	if !p.core.Authorized(r) {
		return "", errors.New("请先解锁 AINT")
	}
	d := app.Document{Action: h.Action, Value: h.Value}
	switch h.Action {
	case "folder":
		return "ok", nil
	case "openData":
		return p.core.Dirs.Root, nil
	case "openLogs":
		return p.core.Dirs.Logs, nil
	case "backup", "download":
		if !strings.EqualFold(filepath.Ext(h.File), ".zip") || !filepath.IsAbs(h.File) {
			return "", errors.New("请选择以 .zip 结尾的文件名")
		}
		err := fsx.WriteAtomic(h.File, fsx.PrivateFilePerm, func(dst io.Writer) error {
			d.Output = dst
			_, err := p.core.Document(r, d)
			return err
		})
		return "ok", err
	case "preview":
		f, err := os.Open(h.File)
		if err != nil {
			return "", err
		}
		defer f.Close()
		d.Input = f
	}
	return p.core.Document(r, d)
}
