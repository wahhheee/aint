// Package hostpipe 通过父进程独占的匿名管道服务桌面窗口和移动端应用。
// 每帧为两个小端 uint32 长度、JSON 头、原始负载。图片和字体不做 Base64 转换。
package hostpipe

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"sync"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/buildinfo"
	"github.com/wahhheee/aint/internal/native"
	"github.com/wahhheee/aint/internal/pkg/errs"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/update"
)

type header struct {
	Kind   string `json:"kind"`
	ID     int    `json:"id,omitzero"`
	Page   int    `json:"page,omitzero"`
	Value  string `json:"value,omitzero"`
	Action string `json:"action,omitzero"`
	File   string `json:"file,omitzero"`
	Status int    `json:"status,omitzero"`
	Error  string `json:"error,omitzero"`
}

const (
	maxHeader  = 256 << 10
	maxPayload = 256 << 20
)

type pipe struct {
	updates  *update.Manager
	core     *app.Native
	endpoint *native.Endpoint
	out      io.Writer
	mu       sync.Mutex // 一帧可能由多次 Write 完成，页面、文件和事件流共享出口。
}

func readFrame(in io.Reader) (header, []byte, error) {
	var h header
	var sizes [2]uint32
	if err := binary.Read(in, binary.LittleEndian, &sizes); err != nil {
		return h, nil, err
	}
	if sizes[0] == 0 || sizes[0] > maxHeader || sizes[1] > maxPayload {
		return h, nil, errors.New("本机应用消息长度无效")
	}
	buf := make([]byte, sizes[0])
	if _, err := io.ReadFull(in, buf); err != nil {
		return h, nil, io.ErrUnexpectedEOF
	}
	if err := jsonx.Unmarshal(buf, &h); err != nil {
		return h, nil, err
	}
	data := make([]byte, sizes[1])
	if _, err := io.ReadFull(in, data); err != nil {
		return h, nil, io.ErrUnexpectedEOF
	}
	return h, data, nil
}

func (p *pipe) send(h header, data []byte) error {
	meta, err := jsonx.Marshal(h)
	if err != nil {
		return err
	}
	if len(meta) > maxHeader || len(data) > maxPayload {
		return errors.New("本机应用响应超过限制")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	sizes := [2]uint32{uint32(len(meta)), uint32(len(data))} //nolint:gosec // 上面已按帧头和负载上限检查
	if err = binary.Write(p.out, binary.LittleEndian, sizes); err != nil {
		return err
	}
	if _, err = p.out.Write(meta); err != nil {
		return err
	}
	if len(data) != 0 {
		_, err = p.out.Write(data)
	}
	return err
}

// Serve 只认宿主发出的文件选择结果。页面消息在独立负载中，不能冒充宿主。
// stdin 关闭意味着窗口已退出或崩溃，取消剩余工作再释放数据库。
func Serve(core *app.Native, in io.Reader, out io.Writer) error {
	p := &pipe{core: core, endpoint: native.New(http.HandlerFunc(core.ServeUI)), out: out}
	p.updates = update.New(buildinfo.Version, core.Dirs.Cache)
	if err := p.send(header{Kind: "ready", Value: "5"}, nil); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	var bridge *native.Channel
	var upload *io.PipeWriter
	var uploading int
	var page int
	var work sync.WaitGroup
	defer func() {
		cancel()
		if upload != nil {
			_ = upload.CloseWithError(context.Canceled)
		}
		if bridge != nil {
			bridge.Close()
		}
		work.Wait()
		p.updates.Wait()
	}()
	for {
		h, data, err := readFrame(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch h.Kind {
		case "background", "foreground":
			if h.Page == page {
				core.SetVisible(h.Kind == "foreground")
			}
		case "detach":
			if h.Page == page && bridge != nil {
				bridge.Close()
				bridge = nil
			}
		case "attach":
			if bridge != nil {
				bridge.Close()
			}
			page = h.Page
			bridge = p.endpoint.Connect(func(ctx context.Context, msg []byte) {
				if ctx.Err() == nil {
					_ = p.send(header{Kind: "message", Page: h.Page}, msg)
				}
			})
		case "message":
			if bridge != nil && page == h.Page {
				bridge.Receive(data)
			}
		case "data", "end":
			// 手机侧文档由系统选择器打开。读写都保持背压，不在内存里积攒整个备份。
			if upload == nil || uploading != h.ID {
				return errors.New("没有匹配的文件传输")
			}
			if h.Kind == "end" {
				var cause error
				if h.Error != "" {
					cause = errors.New("文件读取中断")
				}
				_ = upload.CloseWithError(cause)
				upload = nil
			} else {
				// 预览校验提前失败会关闭读端，宿主还在传输的尾块此后直接丢弃。
				_, _ = upload.Write(data)
			}
		case "resource", "document", "web", "update":
			var input *io.PipeReader
			if h.Kind == "document" && h.Action == "preview" && h.File == "" {
				if upload != nil {
					return errors.New("上一个文件仍在传输")
				}
				input, upload = io.Pipe()
				uploading = h.ID
			}
			work.Go(func() {
				if input != nil {
					defer func() { _ = input.Close() }()
				}
				p.handle(ctx, h, input)
			})
		default:
			return errors.New("本机应用协议不匹配，请使用同一版本的程序")
		}
	}
}

func (p *pipe) handle(ctx context.Context, h header, input *io.PipeReader) {
	reply := header{Kind: h.Kind, ID: h.ID}
	var data []byte
	switch h.Kind {
	case "update":
		var result any
		var err error
		if h.Action == "updateInstall" {
			result, err = p.updates.Install(h.Value)
		} else {
			result, err = p.updates.Command(ctx, h.Action, h.Value)
		}
		if err != nil {
			reply.Error = err.Error()
		} else {
			reply.Value = string(jsonx.MustMarshal(result))
		}
	case "resource":
		res := p.endpoint.Resource(ctx, h.Value)
		reply.Status = res.Status
		data = res.Data
		for _, name := range []string{"Content-Type", "Content-Security-Policy", "Cache-Control", "X-Content-Type-Options", "Content-Disposition"} {
			if v := res.Header.Get(name); v != "" {
				reply.Value += name + ": " + v + "\r\n"
			}
		}
	case "document", "web":
		var v string
		var err error
		if h.Kind == "web" {
			v, err = p.web(ctx, h)
		} else {
			v, err = p.document(ctx, h, input)
		}
		if detail, ok := errs.As(err); ok {
			reply.Error = detail.Message
		} else if err != nil {
			reply.Error = err.Error()
		} else {
			reply.Value = v
		}
	}
	_ = p.send(reply, data)
}
