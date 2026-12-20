// ssh_guardian.go SSH 守护（ssh-guardian）域 gin 路由处理。
//
// 守护为面板内置功能模块：监控循环随面板进程后台运行（详见
// internal/service/sshguard），面板提供开关与状态管理入口；仅宿主机安装的面板可用。
//
// 支持手动指定 SSH 服务名与 SSH 配置源目录（留空 = 按环境自动探测）：
// 提交前可用 /ssh/guardian/validate 预校验，开启 / 应用参数时服务端再严格
// 校验一次（服务须真实存在、目录须为守护库支持的形态且配置语法可校验通过）。
package ssh

import (
	"errors"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/sshguard"
	"cnb.cool/liuyi178/library/response"
)

// GuardianStatus 查询 SSH 守护状态。
//
// @Summary SSH 守护状态
// @Description 返回 ssh-guardian 守护功能模块的初始化/开关/监控状态与生效的 SSH 服务名、配置源目录；available 仅在非 Linux root 或缺失 systemd 时为 false
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/guardian [get]
func (h *Handler) GuardianStatus(c *gin.Context) {
	response.Success(c, "操作成功", sshguard.GetStatus())
}

// GuardianValidate 校验自定义 SSH 服务名与配置源目录（不落盘、不改运行状态）。
//
// @Summary 校验 SSH 守护自定义配置
// @Description 校验 SSH 服务名（systemd 单元是否真实存在）与配置源目录（形态是否被守护库支持、sshd -t 语法是否通过）；留空表示自动探测，直接通过
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.GuardianEnableRequest false "自定义服务名与配置源目录"
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/guardian/validate [post]
func (h *Handler) GuardianValidate(c *gin.Context) {
	var req sshdata.GuardianEnableRequest
	_ = c.ShouldBindJSON(&req)
	result := sshdata.GuardianValidateResult{
		Valid:   true,
		Errors:  []string{},
		Service: sshguard.NormalizeServiceName(req.Service),
	}
	if err := sshguard.ValidateService(req.Service); err != nil {
		result.Valid = false
		result.Errors = append(result.Errors, guardianReason(err))
	}
	if err := sshguard.ValidateSourceDir(req.SourceDir); err != nil {
		result.Valid = false
		result.Errors = append(result.Errors, guardianReason(err))
	}
	response.Success(c, "操作成功", result)
}

// GuardianEnable 开启 SSH 守护。
//
// @Summary 开启 SSH 守护
// @Description 校验自定义项后初始化 ssh-guardian 配置并在面板进程内启动监控循环，面板重启后自动恢复（仅宿主机安装可用）
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.GuardianEnableRequest false "检测间隔与自定义 SSH 服务名 / 配置源目录"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不支持或自定义配置校验未通过"
// @Router /ssh/guardian/enable [post]
func (h *Handler) GuardianEnable(c *gin.Context) {
	var req sshdata.GuardianEnableRequest
	_ = c.ShouldBindJSON(&req)
	if err := sshguard.Enable(guardianParams(req)); err != nil {
		guardianFail(c, "开启 SSH 守护失败", err)
		return
	}
	response.Success(c, "操作成功", sshguard.GetStatus())
}

// GuardianDisable 关闭 SSH 守护。
//
// @Summary 关闭 SSH 守护
// @Description 停止面板进程内的 ssh-guardian 监控循环并清除开关（配置与备份保留）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不支持"
// @Router /ssh/guardian/disable [post]
func (h *Handler) GuardianDisable(c *gin.Context) {
	if err := sshguard.Disable(); err != nil {
		guardianFail(c, "关闭 SSH 守护失败", err)
		return
	}
	response.Success(c, "操作成功", sshguard.GetStatus())
}

// GuardianRestart 应用守护参数并重启监控（守护已开启时用于改配置）。
//
// @Summary 应用参数并重启 SSH 守护
// @Description 校验并应用自定义 SSH 服务名 / 配置源目录与检测间隔，重载守护配置并重启监控循环
// @Tags ssh
// @Accept json
// @Produce json
// @Param body body sshdata.GuardianEnableRequest false "检测间隔与自定义 SSH 服务名 / 配置源目录"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不支持、守护未开启或自定义配置校验未通过"
// @Router /ssh/guardian/restart [post]
func (h *Handler) GuardianRestart(c *gin.Context) {
	var req sshdata.GuardianEnableRequest
	_ = c.ShouldBindJSON(&req)
	if err := sshguard.Apply(guardianParams(req)); err != nil {
		guardianFail(c, "重启 SSH 守护失败", err)
		return
	}
	response.Success(c, "操作成功", sshguard.GetStatus())
}

// GuardianLogs 查询 SSH 守护日志。
//
// @Summary SSH 守护日志
// @Description 返回 ssh-guardian 监控循环最近的守护事件日志（模块内环形缓冲）
// @Tags ssh
// @Produce json
// @Param lines query int false "行数（默认 100，上限 1000）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前环境不支持"
// @Router /ssh/guardian/logs [get]
func (h *Handler) GuardianLogs(c *gin.Context) {
	lines := 100
	if raw := c.Query("lines"); strings.Compare(raw, ``) != 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			lines = n
		}
	}
	logs, err := sshguard.Logs(lines)
	if err != nil {
		guardianFail(c, "读取 SSH 守护日志失败", err)
		return
	}
	if strings.Compare(logs, ``) == 0 {
		logs = `(暂无日志)`
	}
	response.Success(c, "操作成功", sshdata.GuardianLogsResponse{Logs: logs})
}

// guardianParams 请求体 → 守护服务参数。
func guardianParams(req sshdata.GuardianEnableRequest) sshguard.EnableParams {
	return sshguard.EnableParams{
		Interval:  req.Interval,
		Service:   req.Service,
		SourceDir: req.SourceDir,
	}
}

// guardianFail 守护操作错误响应：环境不支持 / 自定义配置不合法 → 400，其余 500。
func guardianFail(c *gin.Context, _ string, err error) {
	switch {
	case errors.Is(err, sshguard.ErrUnavailable), errors.Is(err, sshguard.ErrInvalidConfig), errors.Is(err, sshguard.ErrNotEnabled):
		response.BadRequest(c, guardianReason(err))
	default:
		httperr.Internal(c, err)
	}
}

// guardianReason 去掉错误链前缀，只留具体原因（前端直接展示）。
func guardianReason(err error) string {
	return strings.TrimPrefix(err.Error(), sshguard.ErrInvalidConfig.Error()+`: `)
}
