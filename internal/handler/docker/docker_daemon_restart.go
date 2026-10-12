// docker_daemon_restart.go Docker 守护进程重启 handler。
//
// 高危操作：必须由用户在界面上逐字输入确认文案「确认重启」，
// 后端校验一致才执行（防误触）；执行后等待 Docker API 恢复就绪再返回。
package docker

import (
	"errors"

	"github.com/gin-gonic/gin"

	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
)

// daemonRestartRequest 重启确认请求体。
type daemonRestartRequest struct {
	// Confirm 用户逐字输入的确认文案（必须为「确认重启」）
	Confirm string `json:"confirm"`
}

// DaemonRestart 重启 Docker 守护进程。
//
// @Summary 重启 Docker 守护进程
// @Description 执行 systemctl restart docker 并等待 API 恢复就绪；请求体 confirm 必须为「确认重启」
// @Tags docker
// @Produce json
// @Param body body daemonRestartRequest true "确认信息"
// @Success 200 {object} response.Body "返回 restarted 与 elapsed_seconds"
// @Failure 400 {object} response.Body "确认文案不匹配"
// @Router /manager/docker/daemon_restart [post]
func (h *Handler) DaemonRestart(c *gin.Context) {
	var req daemonRestartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	elapsed, err := h.svc.RestartDaemon(req.Confirm)
	if err != nil {
		_ = c.Error(err)
		if errors.Is(err, dockersvc.ErrRestartConfirm) {
			response.BadRequest(c, `请输入「确认重启」以确认操作`)
			return
		}
		response.ServerError(c, "重启 Docker 失败")
		return
	}
	response.OK(c, gin.H{"restarted": true, "elapsed_seconds": elapsed})
}
