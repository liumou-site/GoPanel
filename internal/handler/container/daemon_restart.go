// daemon_restart.go Docker 守护进程安全重启 handler。
//
// 高危操作：必须由用户在界面上逐字输入确认文案「确认重启」，
// 后端校验一致才执行（防误触）。服务层的流程保证了两件事：
// 重启前备份 daemon.json，重启失败自动还原并恢复，同时在结果里
// 带上最近 200 条 Docker 服务日志。
package container

import (
	"errors"

	"github.com/gin-gonic/gin"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// daemonRestartRequest 重启确认请求体。
type daemonRestartRequest struct {
	// Confirm 用户逐字输入的确认文案（必须为「确认重启」）
	Confirm string `json:"confirm"`
}

// DaemonRestart 安全重启 Docker 守护进程。
//
// @Summary 安全重启 Docker 守护进程
// @Description 重启前备份 daemon.json 并预检（JSON 语法 + 配置项与当前引擎版本的兼容性）；重启失败自动还原旧配置并重启恢复；结果含步骤记录、完整报告、非阻断提醒（advisories）与 Docker 服务最近 200 条日志。请求体 confirm 必须为「确认重启」
// @Tags container
// @Produce json
// @Param body body daemonRestartRequest true "确认信息"
// @Success 200 {object} response.Response "返回 status / restarted / restored / steps / report / logs"
// @Failure 400 {object} response.Response "确认文案不匹配"
// @Router /manager/container/daemon_restart [post]
func (h *Handler) DaemonRestart(c *gin.Context) {
	if !requireDockerOnly(c) {
		return
	}
	var req daemonRestartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	res, err := h.svc.RestartDaemon(req.Confirm)
	if err != nil {
		_ = c.Error(err)
		if errors.Is(err, containersvc.ErrRestartConfirm) {
			response.BadRequest(c, `请输入「确认重启」以确认操作`)
			return
		}
		httperr.Failure(c, "重启 Docker 失败", err)
		return
	}
	response.Success(c, "操作成功", res)
}

// DaemonLogs 读取 Docker 守护进程最近 200 条日志。
//
// @Summary Docker 服务日志
// @Description 返回 docker.service 最近 200 条日志（journald 优先，/var/log/docker.log 兜底）；取不到时返回空内容与说明
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "返回 lines / source / line_count"
// @Router /manager/container/daemon_logs [get]
func (h *Handler) DaemonLogs(c *gin.Context) {
	if !requireDockerOnlyRead(c) {
		return
	}
	response.Success(c, "操作成功", h.svc.DaemonServiceLogs())
}
