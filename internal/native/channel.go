package native

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// Channel 的生命周期与一份页面文档相同。重载或销毁页面会取消其全部订阅和未完成的请求。
type Channel struct {
	e      *Endpoint
	ctx    context.Context
	close  context.CancelFunc
	send   func(context.Context, []byte)
	mu     sync.Mutex
	active map[int]*call
}

type call struct {
	ctx    context.Context
	cancel context.CancelFunc
	upload chan []byte
}

type message struct {
	ID     int    `json:"id"`
	Op     string `json:"op"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Type   string `json:"type"`
	Body   string `json:"body"`
	Chunk  []byte `json:"chunk"`
}

type reply struct {
	ID        int    `json:"id"`
	Op        string `json:"op"`
	Status    int    `json:"status,omitzero"`
	RequestID string `json:"requestId,omitzero"`
	Body      string `json:"body,omitzero"`
}

func (e *Endpoint) Connect(send func(context.Context, []byte)) *Channel {
	ctx, cancel := context.WithCancel(context.Background())
	return &Channel{e: e, ctx: ctx, close: cancel, send: send, active: make(map[int]*call)}
}

func (c *Channel) Close() { c.close() }

func (c *Channel) respond(ctx context.Context, r reply) {
	if ctx.Err() != nil {
		return
	}
	payload, err := jsonx.Marshal(r)
	if err != nil {
		payload = jsonx.MustMarshal(reply{ID: r.ID, Op: "error", Body: "无法编码响应"})
	}
	c.send(ctx, payload)
}

// Receive 按页面发出顺序处理控制消息。上传每次只允许一个待确认的块，业务请求并发执行。
func (c *Channel) Receive(data []byte) {
	var msg message
	if c.ctx.Err() != nil || jsonx.Unmarshal(data, &msg) != nil || msg.ID <= 0 {
		return
	}
	c.mu.Lock()
	existing := c.active[msg.ID]
	if existing != nil {
		c.mu.Unlock()
		switch msg.Op {
		case "cancel":
			existing.cancel()
		case "chunk", "finish":
			if msg.Op == "finish" {
				msg.Chunk = nil
			}
			select {
			case existing.upload <- msg.Chunk:
			default:
				existing.cancel()
			}
		}
		return
	}
	if msg.Op != "request" && msg.Op != "upload" {
		c.mu.Unlock()
		return
	}
	if len(c.active) >= 64 || !strings.HasPrefix(msg.Path, "/api/v1/") {
		c.mu.Unlock()
		// Android 的接收端是主线程，即使回复队列已满也不能阻塞它。
		go c.respond(c.ctx, reply{ID: msg.ID, Op: "error", Body: "请求过多或路径无效"})
		return
	}
	ctx, cancel := context.WithCancel(c.ctx)
	task := &call{ctx: ctx, cancel: cancel}
	if msg.Op == "upload" {
		task.upload = make(chan []byte, 1)
	}
	c.active[msg.ID] = task
	c.mu.Unlock()
	go c.run(task, msg)
}

func (c *Channel) run(task *call, msg message) {
	defer func() {
		task.cancel()
		c.mu.Lock()
		delete(c.active, msg.ID)
		c.mu.Unlock()
	}()
	var body io.Reader = strings.NewReader(msg.Body)
	if task.upload != nil {
		rd, wr := io.Pipe()
		defer func() { _ = rd.Close() }()
		stop := context.AfterFunc(task.ctx, func() { _ = rd.CloseWithError(task.ctx.Err()) })
		defer stop()
		body = rd
		go c.writeUpload(task, msg.ID, wr)
	}
	r, err := c.e.request(task.ctx, msg.Method, msg.Path, body)
	if err != nil || strings.HasSuffix(r.URL.Path, "/export") || !validMethod(msg.Method) {
		c.respond(task.ctx, reply{ID: msg.ID, Op: "error", Body: "本机请求无效"})
		return
	}
	r.Header.Set("Content-Type", msg.Type)
	w := newResponse()
	deliver := func(op string) {
		c.respond(task.ctx, reply{ID: msg.ID, Op: op, Status: w.status, RequestID: w.header.Get("X-Request-ID"), Body: w.buf.String()})
		w.buf.Reset()
	}
	w.flush = func() error {
		if !strings.HasPrefix(w.header.Get("Content-Type"), "text/event-stream") {
			return errors.New("只允许事件流分批返回")
		}
		deliver("events")
		return task.ctx.Err()
	}
	c.e.serve(w, r)
	deliver("response")
}

func validMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (c *Channel) writeUpload(task *call, id int, w *io.PipeWriter) {
	defer func() { _ = w.Close() }()
	for {
		c.respond(task.ctx, reply{ID: id, Op: "ready"})
		select {
		case <-task.ctx.Done():
			_ = w.CloseWithError(task.ctx.Err())
			return
		case b := <-task.upload:
			if b == nil {
				return
			}
			if _, err := w.Write(b); err != nil {
				return
			}
		}
	}
}
