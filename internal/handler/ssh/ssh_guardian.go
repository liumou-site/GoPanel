// ssh_guardian.go SSH 守护（ssh-guardian）域 gin 路由处理。
//
// 守护为面板内置功能模块：监控循环随面板进程后台运行（详见
// internal/service/sshguard），面板提供开关与状态管理入口；仅宿主机安装的面板可用。
package ssh

import (
	"errors"
	"strconv"
	"strings"

	sshdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sshguard"
)

// GuardianStatus 查询 SSH 守护状态。
//
// @Summary SSH 守护状态
// @Description 返回 ssh-guardian 守护功能模块的初始化/开关/监控状态；available 仅在非 Linux root 或缺失 systemd 时为 false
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
// @Description 初始化 ssh-guardian 配置并在面板进程内启动监控循环，面板重启后自动恢复（仅宿主机安装可用）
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
// @Description 停止面板进程内的 ssh-guardian 监控循环并清除开关（配置与备份保留）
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
// @Description 重载守护配置并重启面板进程内的监控循环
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
// @Description 返回 ssh-guardian 监控循环最近的守护事件日志（模块内环形缓冲）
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
