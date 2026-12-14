// proxy_capabilities.go 反向代理域：按部署目标引擎下发网站高级能力清单。
package proxy

import (
	"github.com/gin-gonic/gin"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webengine"
)

// Capabilities 按引擎与站点类型下发可用的高级能力（含参数 schema）。
//
// @Summary 网站高级能力清单
// @Description 按部署目标引擎（deploy_target 解析）与站点类型过滤高级能力；不支持的能力不下发（前端隐藏）
// @Tags proxy
// @Produce json
// @Param deploy_target query string false "部署目标键（来自 /proxy/targets；空按历史默认 caddy）"
// @Param type query string false "站点类型（reverse/static/sub_site/tcp_udp，默认 reverse）"
// @Success 200 {object} response.Response "操作成功"
// @Router /proxy/capabilities [get]
func (h *Handler) Capabilities(c *gin.Context) {
	engine := webengine.EngineFromTargetKey(c.Query("deploy_target"))
	siteType := proxydata.SiteType(c.DefaultQuery("type", string(proxydata.SiteTypeReverse)))
	response.Success(c, "操作成功", webengine.CapabilitiesFor(engine, siteType))
}
