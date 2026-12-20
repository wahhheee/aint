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
	d := app.Document{Action: h.Action, Value: h.Value}
	if p.core.Sandboxed() && (h.File != "" || h.Action == "folder" || h.Action == "openData" || h.Action == "openLogs") {
		return "", errors.New("请使用系统文件选择器")
	}
	switch h.Action {
	case "folder":
		return "ok", nil
	case "previewFolder":
		d.Folder = h.File
	case "openData":
		return p.core.Dirs.Root, nil
	case "openLogs":
		return p.core.Dirs.Logs, nil
	case "backup", "backupEncrypted", "download":
		if h.File == "" {
			buf := bufio.NewWriterSize(streamWriter{p, h.ID}, 128<<10)
			d.Output = buf
			if _, err := p.core.Document(ctx, d); err != nil {
				return "", err
			}
			return "ok", buf.Flush()
		}
		ext := ".zip"
		if h.Action == "backupEncrypted" {
			ext = ".age"
		}
		if !strings.EqualFold(filepath.Ext(h.File), ext) || !filepath.IsAbs(h.File) {
			return "", errors.New("请选择以 " + ext + " 结尾的文件名")
		}
		err := fsx.WriteAtomic(h.File, fsx.PrivateFilePerm, func(dst io.Writer) error {
			d.Output = dst
			_, err := p.core.Document(ctx, d)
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
	return p.core.Document(ctx, d)
}
