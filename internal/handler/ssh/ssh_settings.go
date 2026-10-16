// SSH 域剩余端点：root 登录权限、登录白名单、登录日志。
package ssh

import (
	"errors"
	"strings"

	sshdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/handler/params"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	sshs "cnb.cool/liumou_site/Panel/GoPanel/internal/service/ssh"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sshmanager"
)

// RootLogin 读取 root 登录权限。
//
// @Summary root 登录权限查询
// @Description 返回 PermitRootLogin / PasswordAuthentication / PubkeyAuthentication 当前取值
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/root-login [get]
func (h *Handler) RootLogin(c *gin.Context) {
	info, err := sshs.SSHRootLogin()
	if err != nil {
		response.ServerError(c, "读取 root 登录配置失败: "+sshError(err))
		return
	}
	response.OK(c, info)
}

// SetRootLogin 设置 root 登录权限。
//
// @Summary 设置 root 登录权限
// @Description 设置 PermitRootLogin（禁止 / 仅密钥 / 允许）；写入前自动备份 sshd_config
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/root-login [post]
func (h *Handler) SetRootLogin(c *gin.Context) {
	var req sshdata.RootLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	value := sshdata.RootLogin(strings.ToLower(strings.TrimSpace(req.Value)))
	if !value.Valid() {
		response.BadRequest(c, "档位不合法，仅支持 no / prohibit-password / yes")
		return
	}
	backup, err := sshs.SSHSetRootLogin(value)
	if err != nil {
		response.ServerError(c, "设置 root 登录权限失败: "+sshError(err))
		return
	}
	response.OK(c, sshdata.RootLoginResult{
		Backup: backup,
		Value:  value,
		Label:  value.Label(),
		NeedRS: true, // 提示前端引导用户重载 SSH 服务
	})
}

// Whitelist 读取登录白名单。
//
// @Summary 登录白名单查询
// @Description 返回 AllowUsers / DenyUsers 当前配置
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/whitelist [get]
func (h *Handler) Whitelist(c *gin.Context) {
	wl, err := sshs.SSHWhitelist()
	if err != nil {
		response.ServerError(c, "读取登录白名单失败: "+sshError(err))
		return
	}
	response.OK(c, wl)
}

// SetWhitelist 设置登录白名单。
//
// @Summary 设置登录白名单
// @Description 设置 AllowUsers / DenyUsers；支持 user@来源（IP、CIDR、主机名或 *）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/whitelist [post]
func (h *Handler) SetWhitelist(c *gin.Context) {
	var req sshdata.WhitelistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	mode := sshdata.WhitelistMode(strings.ToLower(strings.TrimSpace(req.Mode)))
	if mode == `` {
		mode = sshdata.WhitelistModeOff
	}
	if !mode.Valid() {
		response.BadRequest(c, "模式不合法，仅支持 allow / deny / off")
		return
	}
	backup, err := sshs.SSHSetWhitelist(mode, req.Entries)
	if err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) {
			response.BadRequest(c, sshError(err))
			return
		}
		response.ServerError(c, "设置登录白名单失败: "+sshError(err))
		return
	}
	response.OK(c, sshdata.WhitelistResult{Backup: backup, Mode: mode})
}

// LoginLog 查询 SSH 登录日志。
//
// @Summary SSH 登录日志
// @Description 解析 /var/log/secure、/var/log/auth.log 与 wtmp，返回 SSH 登录记录（支持账号/IP、结果与来源筛选）
// @Tags ssh
// @Produce json
// @Param keyword query string false "账号或 IP 关键字"
// @Param result query string false "登录结果 success/failed"
// @Param days query int false "查询天数，默认 7"
// @Success 200 {object} response.Body "操作成功"
// @Router /ssh/login-log [get]
func (h *Handler) LoginLog(c *gin.Context) {
	q := &sshdata.LoginQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")),
		Success: strings.TrimSpace(c.Query("success")),
		Source:  strings.TrimSpace(c.Query("source")),
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
	}
	if days := atoi(c, "days"); days > 0 {
		q.Since = sinceDays(days)
	}
	result, err := sshs.SSHLoginLogs(q)
	if err != nil {
		response.ServerError(c, sshError(err))
		return
	}
	response.OK(c, result)
}

// atoi 解析查询参数为 int（非法输入回退 0）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
