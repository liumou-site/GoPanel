// ssh_guardian.go SSH 守护（ssh-guardian）域 gin 路由处理。
//
// 守护服务以独立 systemd 单元运行（详见 internal/service/sshguard），
// 面板仅提供开关与状态管理入口；仅宿主机安装的面板可用。
package ssh

import (
	"errors"
	"strconv"
	"strings"

	sshdata "cnb.cool/liumou.site/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	"cnb.cool/liumou.site/GoPanel/internal/service/sshguard"
)

// GuardianStatus 查询 SSH 守护状态。
//
// @Summary SSH 守护状态
// @Description 返回 ssh-guardian 守护服务的安装/运行/自启状态；available 仅在非 Linux root 或缺失 systemd 时为 false
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/guardian [get]
func (h *Handler) GuardianStatus(c *gin.Context) {
	response.OK(c, sshguard.GetStatus())
}

// GuardianEnable 开启 SSH 守护。
//
// @Summary 开启 SSH 守护
// @Description 初始化 ssh-guardian 配置并注册 systemd 服务，启动并设置开机自启（仅宿主机安装可用）
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.GuardianEnableRequest false "检测间隔（秒），留空取默认值"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持或初始化失败"
// @Router /ssh/guardian/enable [post]
func (h *Handler) GuardianEnable(c *gin.Context) {
	var req sshdata.GuardianEnableRequest
	_ = c.ShouldBindJSON(&req)
	if err := sshguard.Enable(req.Interval); err != nil {
		if errors.Is(err, sshguard.ErrUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "开启 SSH 守护失败: "+err.Error())
		return
	}
	response.OK(c, sshguard.GetStatus())
}

// GuardianDisable 关闭 SSH 守护。
//
// @Summary 关闭 SSH 守护
// @Description 停止 ssh-guardian 服务并取消开机自启（配置与备份保留）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持"
// @Router /ssh/guardian/disable [post]
func (h *Handler) GuardianDisable(c *gin.Context) {
	if err := sshguard.Disable(); err != nil {
		if errors.Is(err, sshguard.ErrUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "关闭 SSH 守护失败: "+err.Error())
		return
	}
	response.OK(c, sshguard.GetStatus())
}

// GuardianRestart 重启 SSH 守护。
//
// @Summary 重启 SSH 守护
// @Description 重启 ssh-guardian systemd 服务
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持"
// @Router /ssh/guardian/restart [post]
func (h *Handler) GuardianRestart(c *gin.Context) {
	if err := sshguard.Restart(); err != nil {
		if errors.Is(err, sshguard.ErrUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "重启 SSH 守护失败: "+err.Error())
		return
	}
	response.OK(c, sshguard.GetStatus())
}

// GuardianLogs 查询 SSH 守护日志。
//
// @Summary SSH 守护日志
// @Description 返回 ssh-guardian 服务最近的 journalctl 日志
// @Tags ssh
// @Produce json
// @Param lines query int false "行数（默认 100，上限 1000）"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "当前环境不支持"
// @Router /ssh/guardian/logs [get]
func (h *Handler) GuardianLogs(c *gin.Context) {
	lines := 100
	if raw := c.Query("lines"); raw != `` {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			lines = n
		}
	}
	logs, err := sshguard.Logs(lines)
	if err != nil {
		if errors.Is(err, sshguard.ErrUnavailable) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "读取 SSH 守护日志失败: "+err.Error())
		return
	}
	if logs == `` {
		logs = `(暂无日志)`
	}
	response.OK(c, gin.H{"logs": logs})
}
