// github_accel_site.go 系统设置「GitHub 加速」站点管理路由。
package settings

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	"cnb.cool/liuyi178/library/response"
)

// GithubSiteList 站点列表（内置 / 动态 / 自定义统一视图）。
//
// @Summary GitHub 加速站点列表
// @Description 返回内置镜像、动态节点与自定义站点的统一视图，含来源、在线状态、失败次数与最后检测时间
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/github_accel/sites [get]
func (h *Handler) GithubSiteList(c *gin.Context) {
	rows, err := storesvc.GithubSiteList(c.Request.Context())
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// GithubSiteCreate 新增自定义站点。
//
// @Summary 新增 GitHub 加速站点
// @Description 新增自定义镜像站（https 前缀，名称与前缀唯一），创建后立即异步探测
// @Tags settings
// @Accept json
// @Produce json
// @Param body body githubsitedata.SiteInput true "站点信息"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /manager/settings/github_accel/sites [post]
func (h *Handler) GithubSiteCreate(c *gin.Context) {
	req := &githubsitedata.SiteInput{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	uuid, err := storesvc.GithubSiteCreate(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", githubsitedata.AccelSiteCreatedResponse{Uuid: uuid})
}

// GithubSiteUpdate 编辑自定义站点。
//
// @Summary 编辑 GitHub 加速站点
// @Description 修改名称 / 前缀 / 启用状态；前缀变化时重置健康状态并重新探测
// @Tags settings
// @Accept json
// @Produce json
// @Param uuid path string true "站点 UUID"
// @Param body body githubsitedata.SiteInput true "站点信息"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /manager/settings/github_accel/sites/{uuid} [put]
func (h *Handler) GithubSiteUpdate(c *gin.Context) {
	req := &githubsitedata.SiteInput{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if err := storesvc.GithubSiteUpdate(c.Param(`uuid`), req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// GithubSiteDelete 删除自定义站点。
//
// @Summary 删除 GitHub 加速站点
// @Description 删除自定义镜像站并清理对应健康状态；内置与动态节点不可删除
// @Tags settings
// @Produce json
// @Param uuid path string true "站点 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "站点不存在"
// @Router /manager/settings/github_accel/sites/{uuid} [delete]
func (h *Handler) GithubSiteDelete(c *gin.Context) {
	if err := storesvc.GithubSiteDelete(c.Param(`uuid`)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// GithubSiteCheck 单站健康检测（同步返回）。
//
// @Summary 检测 GitHub 加速站点
// @Description 对指定自定义站点立即 HEAD 探测并落库在线状态
// @Tags settings
// @Produce json
// @Param uuid path string true "站点 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "站点不存在"
// @Router /manager/settings/github_accel/sites/{uuid}/check [post]
func (h *Handler) GithubSiteCheck(c *gin.Context) {
	if err := storesvc.GithubSiteCheckNow(c.Request.Context(), c.Param(`uuid`)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// GithubSiteCheckAll 全量健康检测。
//
// @Summary 全量检测加速站点
// @Description 并发探测内置、动态与启用的自定义站点，返回刷新后的统一站点视图
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/github_accel/check_all [post]
func (h *Handler) GithubSiteCheckAll(c *gin.Context) {
	rows, err := storesvc.GithubSiteProbeAll(c.Request.Context())
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", rows)
}
