// proxy_config.go 反向代理域：网站配置预览与导出（nginx / caddy 渲染）。
package proxy

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	proxyserverdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/proxyserver"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysconfig/configsync"
)

// PreviewConfig 按类型渲染网站配置（nginx / caddy），用于预览与导出。
//
// @Summary 网站配置预览
// @Description 按指定服务类型渲染单个网站的配置内容（不落盘）
// @Tags proxy
// @Produce json
// @Param id path int true "代理ID"
// @Param type query string false "服务类型：nginx / caddy（默认 caddy）"
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/{id}/config [get]
func (h *Handler) PreviewConfig(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	m, _, err := h.svc.View(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "反向代理不存在")
			return
		}
		response.ServerError(c, "查询反向代理失败")
		return
	}
	kind := c.Query("type")
	content, err := configsync.ConfigSyncSvc.RenderFor(m, kind)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "生成网站配置失败")
		return
	}
	response.OK(c, proxyserverdata.ConfigPreviewResult{
		Content:  content,
		Type:     configSyncTypeOf(kind),
		FileName: configsync.ConfigFileName(m, kind),
	})
}

// Preview 按提交的站点字段渲染配置（未落库，供新增/编辑表单预览；
// 站点经 upstream_uuid 直挂单个上游组）。
//
// @Summary 网站配置预览（表单）
// @Description 按指定服务类型渲染未落库的站点配置，用于新增/编辑表单的预览步骤
// @Tags proxy
// @Accept json
// @Produce json
// @Param type query string false "服务类型：nginx / caddy（默认 caddy）"
// @Param body body proxy.payload true "站点字段（含 upstream_uuid）"
// @Success 200 {object} response.Body "操作成功"
// @Router /proxy/preview [post]
func (h *Handler) Preview(c *gin.Context) {
	var p payload
	if err := c.ShouldBindJSON(&p); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	p.ApplyDefaults()
	kind := c.Query("type")
	content, err := configsync.ConfigSyncSvc.RenderPreview(&p.ReverseProxy, kind)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "生成网站配置失败")
		return
	}
	response.OK(c, proxyserverdata.ConfigPreviewResult{
		Content:  content,
		Type:     configSyncTypeOf(kind),
		FileName: configsync.ConfigFileName(&p.ReverseProxy, kind),
	})
}

// configSyncTypeOf 归一化预览/导出的服务类型标记（openresty 与 nginx 同格式）
func configSyncTypeOf(kind string) string {
	switch kind {
	case `nginx`, `openresty`:
		return `nginx`
	}
	return `caddy`
}
