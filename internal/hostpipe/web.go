package hostpipe

import (
	"context"
	"errors"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// Web 服务控制只存在于宿主管道中，不向浏览器注册控制路由。
func (p *pipe) web(ctx context.Context, h header) (string, error) {
	switch h.Action {
	case "webStatus":
	case "startWeb":
		var opts app.WebOptions
		if err := jsonx.Unmarshal([]byte(h.Value), &opts); err != nil {
			return "", errors.New("无效的 Web 服务设置")
		}
		if err := p.core.StartWeb(ctx, opts); err != nil {
			return "", err
		}
	case "stopWeb":
		p.core.StopWeb()
	default:
		return "", errors.New("未知的 Web 服务操作")
	}
	body, err := jsonx.Marshal(p.core.WebStatus())
	return string(body), err
}
