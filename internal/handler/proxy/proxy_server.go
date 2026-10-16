// proxy_server.go 反向代理域：网站服务（nginx / caddy）状态与默认服务设置。
package proxy

import (
	"github.com/gin-gonic/gin"

	proxyserverdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxyserver"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysconfig/proxyserver"
)

// ServerStatus 网站服务（nginx / caddy）状态与默认服务。
//
// @Summary 网站服务状态
// @Description 检测 nginx / caddy 的安装与运行状态，并返回当前默认服务
// @Tags proxy
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/server-status [get]
func (h *Handler) ServerStatus(c *gin.Context) {
	def, auto := proxyserver.Resolve()
	response.OK(c, proxyserverdata.ServerStatusResult{
		Status:  proxyserver.Detect(),
		Default: def,
		Auto:    auto,
	})
}

// SetServerDefault 设置默认网站服务（nginx / caddy，空表示恢复自动检测）。
//
// @Summary 设置默认网站服务
// @Description 两个服务都安装并运行时，由用户在设置中指定默认服务
// @Tags proxy
// @Accept json
// @Produce json
// @Param body body proxyserverdata.SaveDefaultRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/server-default [post]
func (h *Handler) SetServerDefault(c *gin.Context) {
	var req proxyserverdata.SaveDefaultRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := proxyserver.SetDefault(req.Server); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	def, auto := proxyserver.Resolve()
	response.OK(c, proxyserverdata.ServerStatusResult{
		Status:  proxyserver.Detect(),
		Default: def,
		Auto:    auto,
	})
}
