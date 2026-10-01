// Package cron 系统定时任务管理域 gin 路由处理（仅宿主机安装可用）。
package cron

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	crontabsvc "cnb.cool/liumou.site/GoPanel/internal/service/crontab"
)

// Handler 定时任务域路由处理器。
type Handler struct{}

// New 创建定时任务处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`list`, h.List)
	g.POST(`job`, h.Create)
	g.PUT(`job`, h.Update)
	g.DELETE(`job`, h.Delete)
	g.POST(`job/toggle`, h.Toggle)
}

// jobID 读取任务标识参数
func jobID(c *gin.Context) string {
	return strings.TrimSpace(c.Query("id"))
}

// List 定时任务列表。
//
// @Summary 定时任务列表
// @Description 返回用户 crontab、/etc/crontab 与 /etc/cron.d 下的全部定时任务及可管理的来源文件；available 仅在非 Linux root 环境为 false
// @Tags cron
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /cron/list [get]
func (h *Handler) List(c *gin.Context) {
	response.OK(c, crontabsvc.Svc.List())
}

// Create 新增定时任务。
//
// @Summary 新增定时任务
// @Description 追加一条定时任务到指定来源（用户 crontab / /etc/crontab / /etc/cron.d/ 文件）
// @Tags cron
// @Accept json
// @Produce json
// @Param body body crontabsvc.CreateRequest true "任务参数"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误或环境不支持"
// @Router /cron/job [post]
func (h *Handler) Create(c *gin.Context) {
	var req crontabsvc.CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	job, err := crontabsvc.Svc.Create(&req)
	switch {
	case err == nil:
		response.OK(c, job)
	case errors.Is(err, crontabsvc.ErrUnavailable), errors.Is(err, crontabsvc.ErrInvalidInput):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "新增定时任务失败: "+err.Error())
	}
}

// Update 更新定时任务。
//
// @Summary 更新定时任务
// @Description 按任务标识更新调度表达式 / 命令 / 执行用户 / 启用状态
// @Tags cron
// @Accept json
// @Produce json
// @Param id query string true "任务标识（列表返回的 id）"
// @Param body body crontabsvc.UpdateRequest true "任务参数"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误或任务不存在"
// @Router /cron/job [put]
func (h *Handler) Update(c *gin.Context) {
	var req crontabsvc.UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	job, err := crontabsvc.Svc.Update(jobID(c), &req)
	switch {
	case err == nil:
		response.OK(c, job)
	case errors.Is(err, crontabsvc.ErrUnavailable), errors.Is(err, crontabsvc.ErrInvalidInput),
		errors.Is(err, crontabsvc.ErrNotFound):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "更新定时任务失败: "+err.Error())
	}
}

// Toggle 启用 / 禁用定时任务。
//
// @Summary 启用/禁用定时任务
// @Description 按任务标识切换启用状态（禁用 = 行首注释）
// @Tags cron
// @Accept json
// @Produce json
// @Param id query string true "任务标识（列表返回的 id）"
// @Param body body crontabsvc.UpdateRequest false "仅需 enabled 字段"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "任务不存在或环境不支持"
// @Router /cron/job/toggle [post]
func (h *Handler) Toggle(c *gin.Context) {
	var req crontabsvc.UpdateRequest
	_ = c.ShouldBindJSON(&req)
	job, err := crontabsvc.Svc.Toggle(jobID(c), req.Enabled)
	switch {
	case err == nil:
		response.OK(c, job)
	case errors.Is(err, crontabsvc.ErrUnavailable), errors.Is(err, crontabsvc.ErrNotFound):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "更新定时任务状态失败: "+err.Error())
	}
}

// Delete 删除定时任务。
//
// @Summary 删除定时任务
// @Description 按任务标识整行删除定时任务
// @Tags cron
// @Produce json
// @Param id query string true "任务标识（列表返回的 id）"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "任务不存在或环境不支持"
// @Router /cron/job [delete]
func (h *Handler) Delete(c *gin.Context) {
	err := crontabsvc.Svc.Delete(jobID(c))
	switch {
	case err == nil:
		response.OK(c, nil)
	case errors.Is(err, crontabsvc.ErrUnavailable), errors.Is(err, crontabsvc.ErrNotFound):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "删除定时任务失败: "+err.Error())
	}
}
