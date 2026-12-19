package hostpipe

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/pkg/fsx"
)

type streamWriter struct {
	pipe *pipe
	id   int
}

func (w streamWriter) Write(data []byte) (int, error) {
	n := 0
	for len(data) != 0 {
		length := min(len(data), 128<<10)
		if err := w.pipe.send(header{Kind: "data", ID: w.id}, data[:length]); err != nil {
			return n, err
		}
		n += length
		data = data[length:]
	}
	return n, nil
}

func (p *pipe) document(ctx context.Context, h header, input *io.PipeReader) (string, error) {
	r := p.endpoint.Session(ctx)
	if h.Action == "rescue" || h.Action == "prepareRescue" {
		if !p.core.Sandboxed() || h.File != "" {
			return "", errors.New("仅允许手机通过系统文件选择器导出")
		}
	} else if !p.core.Authorized(r) {
		return "", errors.New("请先解锁 AINT")
	}
	d := app.Document{Action: h.Action, Value: h.Value}
	if p.core.Sandboxed() && (h.File != "" || h.Action == "folder" || h.Action == "openData" || h.Action == "openLogs") {
		return "", errors.New("请使用系统文件选择器")
	}
	switch h.Action {
	case "folder":
		return "ok", nil
	case "openData":
		return p.core.Dirs.Root, nil
	case "openLogs":
		return p.core.Dirs.Logs, nil
	case "backup", "rescue", "download":
		if h.File == "" {
			buf := bufio.NewWriterSize(streamWriter{p, h.ID}, 128<<10)
			d.Output = buf
			if _, err := p.core.Document(r, d); err != nil {
				return "", err
			}
			return "ok", buf.Flush()
		}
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
		if input != nil {
			d.Input = input
			break
		}
		f, err := os.Open(h.File)
		if err != nil {
			return "", err
		}
		defer f.Close()
		d.Input = f
	}
	return p.core.Document(r, d)
}
