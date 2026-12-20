// github_accel.go 系统设置「GitHub 加速」读写与测速路由。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings/store"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// GithubAccelProbeView 测速结果连同测试目标一并回给前端，便于核对口径。
type GithubAccelProbeView struct {
	Target  string                            `json:"target"`
	Results []settingsstore.MirrorProbeResult `json:"results"`
}

// GithubAccelGet 查询 GitHub 加速设置。
//
// @Summary GitHub 加速设置查询
// @Description 返回二进制应用 GitHub 加速开关、节点列表 API、内置镜像、探测间隔与下载超时
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response{data=settingsstore.GithubAccelSettings} "操作成功"
// @Router /manager/settings/github_accel [get]
func (h *Handler) GithubAccelGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.GithubAccelGet())
}

// GithubAccelSave 保存 GitHub 加速设置；保存后清掉旧镜像排名缓存。
//
// @Summary 保存 GitHub 加速设置
// @Description 保存开关、节点列表 API、内置镜像前缀、测速间隔、下载超时与竞速开关；非法 https 前缀会被剔除或回退默认
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsstore.SaveGithubAccelRequest true "请求体"
// @Success 200 {object} response.Response{data=settingsstore.GithubAccelSettings} "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /manager/settings/github_accel [post]
func (h *Handler) GithubAccelSave(c *gin.Context) {
	req := &settingsstore.SaveGithubAccelRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := settingssvc.GithubAccelSave(*req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "保存 GitHub 加速设置失败", err)
		return
	}
	storesvc.ClearGithubMirrorCache()
	response.Success(c, "操作成功", cfg)
}

// GithubAccelProbe 用固定 release 资产 HEAD 请求测试所有候选节点。
//
// @Summary 测试 GitHub 加速节点
// @Description 对内置与动态节点并发 HEAD 探测，返回按延迟排序的可达性与耗时（不下载正文）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response{data=settings.GithubAccelProbeView} "操作成功"
// @Router /manager/settings/github_accel/probe [post]
func (h *Handler) GithubAccelProbe(c *gin.Context) {
	cfg := settingssvc.GithubAccelGet()
	results := storesvc.ForceGithubMirrorProbe(c.Request.Context(), *cfg)
	response.Success(c, "操作成功", GithubAccelProbeView{Target: storesvc.GithubAccelProbeTarget(), Results: results})
}
