// proxy_config.go 反向代理域：网站配置预览与导出（nginx / caddy 渲染）。
package proxy

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	proxyserverdata "cnb.cool/liumou178/GoPanel/internal/model/proxyserver"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	websvcsrv "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
	"cnb.cool/liuyi178/library/response"
)

// previewRenderTarget 构造预览用的渲染目标：deploy_target 可用且引擎与请求的
// 预览类型一致时按真实目标渲染（含 docker 路径映射）；否则退化为通用格式预览。
func previewRenderTarget(kind, deployTarget string) configsync.RenderTarget {
	target := websvcsrv.ResolveTarget(strings.TrimSpace(deployTarget))
	if target == nil || !target.Installed || !sameRenderKind(kind, target.Kind) {
		return configsync.NewRenderTarget(kind)
	}
	return websvcsrv.RenderTargetOf(target)
}

// sameRenderKind nginx 与 openresty 共用配置格式，空类型按历史默认 caddy。
func sameRenderKind(kind, targetKind string) bool {
	normalize := func(v string) string {
		v = strings.ToLower(strings.TrimSpace(v))
		if strings.Compare(v, ``) == 0 {
			return `caddy`
		}
		if strings.Compare(v, `openresty`) == 0 {
			return `nginx`
		}
		return v
	}
	return strings.Compare(normalize(kind), normalize(targetKind)) == 0
}

// renderPreviewContent 取渲染产物中的主配置文件内容（1Panel 布局片段在前）。
func renderPreviewContent(files []configsync.SiteFile, fallback string) string {
	if len(files) == 0 {
		return fallback
	}
	return files[len(files)-1].Content
}

// PreviewConfig 按类型渲染网站配置（nginx / caddy），用于预览与导出。
//
// @Summary 网站配置预览
// @Description 按指定服务类型渲染单个网站的配置内容（不落盘）；带 deploy_target 时按真实目标渲染
// @Tags proxy
// @Produce json
// @Param id path int true "代理ID"
// @Param type query string false "服务类型：nginx / openresty / caddy（默认 caddy）"
// @Param deploy_target query string false "部署目标键（来自 /proxy/targets；提供时按真实目标渲染）"
// @Success 200 {object} response.Response "操作成功"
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
		httperr.Failure(c, "查询反向代理失败", err)
		return
	}
	kind := c.Query("type")
	deployTarget := c.Query("deploy_target")
	if strings.TrimSpace(deployTarget) == `` {
		deployTarget = m.DeployTarget
	}
	files, err := configsync.ConfigSyncSvc.RenderForTarget(m, previewRenderTarget(kind, deployTarget))
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "生成网站配置失败", err)
		return
	}
	content := renderPreviewContent(files, ``)
	response.Success(c, "操作成功", proxyserverdata.ConfigPreviewResult{
		Content:  content,
		Type:     configSyncTypeOf(kind),
		FileName: configsync.ConfigFileName(m, kind),
	})
}

// Preview 按提交的站点字段渲染配置（未落库，供新增/编辑表单预览；
// 站点经 upstream_uuid 直挂单个上游组）。
//
// @Summary 网站配置预览（表单）
// @Description 按指定服务类型渲染未落库的站点配置；带 deploy_target 时按真实目标渲染
// @Tags proxy
// @Accept json
// @Produce json
// @Param type query string false "服务类型：nginx / openresty / caddy（默认 caddy）"
// @Param deploy_target query string false "部署目标键（来自 /proxy/targets；提供时按真实目标渲染）"
// @Param body body proxy.payload true "站点字段（含 upstream_uuid）"
// @Success 200 {object} response.Response "操作成功"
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
	files, err := configsync.ConfigSyncSvc.RenderForTarget(&p.ReverseProxy, previewRenderTarget(kind, c.Query("deploy_target")))
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "生成网站配置失败", err)
		return
	}
	content := renderPreviewContent(files, ``)
	response.Success(c, "操作成功", proxyserverdata.ConfigPreviewResult{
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
