// proxy_apply.go 反向代理域：站点配置落盘目标与落盘动作（宿主机 / 容器双形态）。
package proxy

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/handler/params"
	proxyserverdata "cnb.cool/liumou.site/GoPanel/internal/model/proxyserver"
	"cnb.cool/liumou.site/GoPanel/internal/response"
	websvcsrv "cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/webserver"
)

// Targets 列出站点配置可落盘的目标服务（native + docker 两类形态）。
//
// @Summary 站点落盘目标列表
// @Description 探测本机可用 Web 服务（宿主机安装与容器运行分别列出），返回配置目录、可写性与运行状态
// @Tags proxy
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/targets [get]
func (h *Handler) Targets(c *gin.Context) {
	response.OK(c, websvcsrv.Targets())
}

// ApplySite 将站点配置落盘到目标服务（渲染 → 写入 → 检查失败回滚 → 重载）。
//
// @Summary 站点配置落盘
// @Description 将单个站点的配置写入目标 Web 服务（宿主机 nginx/caddy 或容器 openresty/nginx），检查通过后重载
// @Tags proxy
// @Accept json
// @Produce json
// @Param id path int true "站点ID"
// @Param body body proxyserverdata.ConfigApplyRequest true "落盘请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/{id}/apply [post]
func (h *Handler) ApplySite(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	var req proxyserverdata.ConfigApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	m, _, err := h.svc.View(id)
	if err != nil {
		response.NotFound(c, "反向代理不存在")
		return
	}
	result, err := websvcsrv.ApplySite(m, req.Target)
	if err != nil {
		response.BadRequest(c, "落盘失败："+err.Error())
		return
	}
	// 记录落盘位置（列表展示 + 删除站点时清理）
	if err := h.svc.MarkDeployed(id, result.ConfFile, result.Target); err != nil {
		c.Error(err)
		response.ServerError(c, "记录落盘位置失败")
		return
	}
	response.OK(c, result)
}

// ApplyAll 将数据库中全部站点配置落盘到目标服务（整体一次检查 + 重载）。
//
// @Summary 全量落盘站点配置
// @Description 将数据库中全部站点渲染并写入目标 Web 服务配置目录（内容一致的跳过），整体检查通过后重载
// @Tags proxy
// @Accept json
// @Produce json
// @Param body body proxyserverdata.ConfigApplyRequest true "落盘请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/apply-all [post]
func (h *Handler) ApplyAll(c *gin.Context) {
	var req proxyserverdata.ConfigApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	result, err := websvcsrv.ApplyAll(req.Target)
	if err != nil {
		response.BadRequest(c, "全量落盘失败："+err.Error())
		return
	}
	// 回写各站点的落盘记录（与单站 Apply 一致，删除站点时可清理文件）
	for _, item := range result.Results {
		if item.ConfFile != `` && item.ProxyID > 0 {
			_ = h.svc.MarkDeployed(item.ProxyID, item.ConfFile, result.Target)
		}
	}
	response.OK(c, result)
}
