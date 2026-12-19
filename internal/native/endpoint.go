// Package native 把已有路由接入系统 WebView。请求只经过进程内的 Handler，不创建监听器。
// 资源通道只接受内置页面和素材；业务调用、订阅和文件传输使用与页面绑定的消息通道。
package native

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const Origin = "https://aint.invalid"

type Endpoint struct {
	handler http.Handler
	cookies *cookiejar.Jar
}

func New(handler http.Handler) *Endpoint {
	jar, _ := cookiejar.New(nil)
	return &Endpoint{handler: handler, cookies: jar}
}

// Session 只向同一进程中的宿主操作提供认证信息，页面无权读取会话 Cookie。
func (e *Endpoint) Session(ctx context.Context) *http.Request {
	r, _ := e.request(ctx, http.MethodGet, "/", nil)
	return r
}

// 该地址仅用作进程内路由的 Host 和会话键，永远不会传给 HTTP 客户端。
const local = "https://localhost"

func (e *Endpoint) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\#\r\n") {
		return nil, fmt.Errorf("无效的本机路径")
	}
	r, err := http.NewRequestWithContext(ctx, method, local+path, body)
	if err != nil || !validPath(r.URL) {
		return nil, fmt.Errorf("无效的本机路径")
	}
	r.RemoteAddr = "127.0.0.1:0"
	for _, cookie := range e.cookies.Cookies(r.URL) {
		r.AddCookie(cookie)
	}
	return r, nil
}

func (e *Endpoint) serve(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	e.handler.ServeHTTP(w, r)
	if w.Header().Get("Set-Cookie") != "" {
		response := http.Response{Header: w.Header()}
		e.cookies.SetCookies(r.URL, response.Cookies())
	}
}

// Resource 是交给 WebView 的资源。保留内容类型和 CSP，避免素材被提升为可执行文档。
type Resource struct {
	Status int
	Header http.Header
	Data   []byte
}

var (
	exportPath    = regexp.MustCompile(`^/api/v1/works/[^/]+/versions/[^/]+/export$`)
	mediaPath     = regexp.MustCompile(`^/api/v1/((assets|uploads)/[a-f0-9]{64}|saves/[^/]+/debug/calls/[^/]+/images/[^/]+)$`)
	draftFilePath = regexp.MustCompile(`^/api/v1/drafts/[^/]+/file$`)
	pagePath      = regexp.MustCompile(`^/(studio|settings|(?:settings|edit|works|play)/[^/]+)?$`)
)

func validPath(u *url.URL) bool {
	return path.Clean(u.Path) == u.Path && !strings.ContainsAny(u.Path, "\\\x00\n\r") &&
		!strings.Contains(strings.ToLower(u.EscapedPath()), "%2f")
}

func Trusted(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "aint.invalid" && u.User == nil && validPath(u)
}

// DocumentURL 只允许内置界面的顶层路由。图片、下载和用户导入的文件均不能承载消息通道。
func DocumentURL(raw string) bool {
	if !Trusted(raw) {
		return false
	}
	u, _ := url.Parse(raw)
	return pagePath.MatchString(u.Path)
}

func (e *Endpoint) Resource(ctx context.Context, raw string) Resource {
	denied := Resource{Status: http.StatusForbidden, Header: http.Header{"Content-Type": {"text/plain"}}}
	if !Trusted(raw) {
		return denied
	}
	u, _ := url.Parse(raw)
	if u.Path == "/favicon.ico" || u.Path == "/index.html" {
		return denied
	}
	imagePreview := draftFilePath.MatchString(u.Path) && u.Query().Has("image")
	if strings.HasPrefix(u.Path, "/api/") && !mediaPath.MatchString(u.Path) && !imagePreview {
		return denied
	}
	r, err := e.request(ctx, http.MethodGet, u.RequestURI(), nil)
	if err != nil {
		return denied
	}
	w := newResponse()
	e.serve(w, r)
	w.header.Set("X-Content-Type-Options", "nosniff")
	return Resource{Status: w.status, Header: w.header, Data: w.buf.Bytes()}
}

type response struct {
	header http.Header
	status int
	buf    bytes.Buffer
	flush  func() error
}

func newResponse() *response                    { return &response{header: make(http.Header), status: http.StatusOK} }
func (w *response) Header() http.Header         { return w.header }
func (w *response) WriteHeader(status int)      { w.status = status }
func (w *response) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *response) FlushError() error {
	if w.flush != nil {
		return w.flush()
	}
	return nil
}
