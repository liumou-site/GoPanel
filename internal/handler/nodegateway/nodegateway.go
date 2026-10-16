// Package nodegateway 主节点资源反代网关的 gin 路由处理。
//
// 路由形态：ANY /api/node/:id/*path —— :id 为受管节点 UUID，
// *path 是该节点上的资源接口路径（与面板本机资源接口同形）。
// 代理细节全在 service/nodegateway，这里只做「解析节点 → 构造代理 → 输出错误」。
package nodegateway

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	nodegatewaysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/nodegateway"
)

// Handler 资源反代网关注册器。
type Handler struct {
	svc *nodegatewaysvc.Service // 反代服务（目标解析 + 代理构造）
}

// New 创建反代网关处理器。
func New(svc *nodegatewaysvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录；节点令牌不通过这条链，见 server/routes_agent.go）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.Any(`/:id/*path`, h.Proxy)
}

// Proxy 把请求反代到目标节点的 agent 侧同名资源接口。
//
// 刻意不带 swagger 注解：本路由是 `Any` 通配（GET/POST/PUT/DELETE/PATCH 全部透传），
// 而 swag 只认固定 HTTP 方法，写成 `[any]` 会让 `swag init` 直接失败（invalid method），
// 写成单一方法又会把文档写成错的。资源接口的文档以节点侧同名接口为准。
func (h *Handler) Proxy(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	target, err := h.svc.Resolve(uuid)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "节点不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "节点未签发接入令牌，请先重置令牌")
		default:
			_ = c.Error(err)
			response.ServerError(c, "节点信息解析失败")
		}
		return
	}
	proxy := nodegatewaysvc.NewReverseProxy(target, c.Param(`path`), func(_ http.ResponseWriter, _ *http.Request, perr error) {
		// 反代失败统一按网关错误返回：调用方看到的是「节点不可达」，而不是本机 500。
		// 错误里必须带上目标节点与接入地址——只留一句「节点不可达」的话，
		// 「节点掉线」「地址配错」「节点侧资源接口报错」在日志里长得一模一样。
		_ = c.Error(fmt.Errorf(`反代到节点 %s（%s）失败: %w`, target.Uuid, target.Endpoint(), perr))
		response.Error(c, http.StatusBadGateway, "节点不可达："+perr.Error())
	})
	proxy.ServeHTTP(c.Writer, c.Request)
}
