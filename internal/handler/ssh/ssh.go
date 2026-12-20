// Package ssh 宿主机 SSH 管理域 gin 路由处理。
//
// 迁移自 backend/handler/ssh.go：REST 风格，
// 语义与旧接口一一对应（状态/重载/公钥 CRUD/生成/私钥 CRUD/守护/root 登录/白名单/登录日志）。
package ssh

import (
	"errors"
	"strings"
	"time"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	sshs "cnb.cool/liumou178/GoPanel/internal/service/ssh"
	"cnb.cool/liumou178/GoPanel/internal/service/sshmanager"
	"cnb.cool/liuyi178/library/response"
)

// Handler SSH 域路由处理器（无状态，包级服务函数）。
type Handler struct{}

// New 创建 SSH 处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`status`, h.Status)
	g.POST(`restart`, h.Restart)
	g.GET(`keys`, h.KeyIndex)
	g.POST(`keys`, h.KeyAdd)
	g.POST(`keys/generate`, h.KeyGenerate)
	g.POST(`keys/:id/toggle`, h.KeyToggle)
	g.DELETE(`keys/:id`, h.KeyDelete)
	g.GET(`private-keys`, h.PrivateKeyIndex)
	g.POST(`private-keys`, h.PrivateKeyCreate)
	g.POST(`private-keys/import`, h.PrivateKeyImport)
	g.GET(`private-keys/:name`, h.PrivateKeyDetail)
	g.DELETE(`private-keys/:name`, h.PrivateKeyDelete)
	g.GET(`guardian`, h.GuardianStatus)
	g.POST(`guardian/validate`, h.GuardianValidate)
	g.POST(`guardian/enable`, h.GuardianEnable)
	g.POST(`guardian/disable`, h.GuardianDisable)
	g.POST(`guardian/restart`, h.GuardianRestart)
	g.GET(`guardian/logs`, h.GuardianLogs)
	g.POST(`terminal_ticket`, h.TerminalTicket)
	g.GET(`terminal_access`, h.TerminalAccess)
	g.GET(`terminal_security`, h.TerminalSecurity)
	g.POST(`terminal_security`, h.TerminalSecuritySet)
	g.POST(`terminal_security/verify`, h.TerminalSecurityVerify)
	g.GET(`login-mode`, h.LoginMode)
	g.POST(`login-mode`, h.SetLoginMode)
	g.GET(`root-login`, h.RootLogin)
	g.POST(`root-login`, h.SetRootLogin)
	g.GET(`whitelist`, h.Whitelist)
	g.POST(`whitelist`, h.SetWhitelist)
	g.GET(`login-log`, h.LoginLog)
}

// Status SSH 概览：服务状态与执行环境。
//
// @Summary SSH 服务状态
// @Description 返回本机 sshd 服务状态与关键配置（root 登录、密码/公钥认证开关）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/status [get]
func (h *Handler) Status(c *gin.Context) {
	response.Success(c, "操作成功", sshdata.StatusResult{
		Status:      sshs.SSHStatus(),
		Environment: sshs.SSHEnvironment(),
	})
}

// Restart 重载或重启 SSH 服务。
//
// @Summary 重载 SSH 服务
// @Description 重载 sshd（reload 失败时自动回退 restart）以应用配置改动
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/restart [post]
func (h *Handler) Restart(c *gin.Context) {
	action := strings.TrimSpace(c.Query("action"))
	if strings.Compare(action, ``) == 0 {
		action = `restart`
	}
	if err := sshs.SSHRestart(action); err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) {
			response.BadRequest(c, sshError(err))
			return
		}
		response.ServerError(c, "SSH 服务操作失败: "+sshError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// KeyIndex 列出目标用户 authorized_keys 中的公钥。
//
// @Summary SSH 公钥列表
// @Description 返回 authorized_keys 中的公钥列表（含 SHA256 指纹与算法类型）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/keys [get]
func (h *Handler) KeyIndex(c *gin.Context) {
	userName := strings.TrimSpace(c.Query("user"))
	keys, path, err := sshs.SSHListKeys(userName)
	if err != nil {
		response.ServerError(c, "读取 SSH 公钥失败: "+sshError(err))
		return
	}
	if keys == nil {
		keys = []*sshdata.AuthorizedKey{}
	}
	response.Success(c, "操作成功", sshdata.KeyListResult{
		List:        keys,
		Total:       len(keys),
		User:        firstNonEmpty(userName, `root`),
		Path:        path,
		Environment: sshs.SSHEnvironment(),
	})
}

// KeyAdd 新增公钥。
//
// @Summary 新增 SSH 公钥
// @Description 向 authorized_keys 追加一条公钥
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/keys [post]
func (h *Handler) KeyAdd(c *gin.Context) {
	var req sshdata.KeyAddRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	key, err := sshs.SSHAddKey(strings.TrimSpace(req.User), req.PublicKey)
	if err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) {
			response.BadRequest(c, sshError(err))
			return
		}
		response.ServerError(c, "新增公钥失败: "+sshError(err))
		return
	}
	response.Success(c, "操作成功", sshdata.KeyResult{Key: key})
}

// KeyToggle 启用/禁用一条公钥。
//
// @Summary 启用/禁用 SSH 公钥
// @Description 按 ID 启用或禁用指定公钥
// @Tags ssh
// @Produce json
// @Param id path int true "公钥ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/keys/{id}/toggle [post]
func (h *Handler) KeyToggle(c *gin.Context) {
	var req sshdata.ToggleKeyRequest
	_ = c.ShouldBindJSON(&req)
	disabled := false
	if req.Disabled != nil {
		disabled = *req.Disabled
	}
	err := sshs.SSHToggleKey(strings.TrimSpace(c.Query("user")), c.Param("id"), disabled)
	switch {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, sshmanager.ErrNotFound):
		response.NotFound(c, sshError(err))
	default:
		response.ServerError(c, "更新公钥状态失败: "+sshError(err))
	}
}

// KeyDelete 删除公钥。
//
// @Summary 删除 SSH 公钥
// @Description 按 ID 从 authorized_keys 中删除公钥
// @Tags ssh
// @Produce json
// @Param id path int true "公钥ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/keys/{id} [delete]
func (h *Handler) KeyDelete(c *gin.Context) {
	err := sshs.SSHRemoveKey(strings.TrimSpace(c.Query("user")), c.Param("id"))
	switch {
	case err == nil:
		response.Success(c, "操作成功", nil)
	case errors.Is(err, sshmanager.ErrNotFound):
		response.NotFound(c, sshError(err))
	default:
		response.ServerError(c, "删除公钥失败: "+sshError(err))
	}
}

// KeyGenerate 生成密钥对（不落盘）。
//
// @Summary 生成 SSH 密钥对
// @Description 在线生成 ed25519 / RSA / ECDSA 密钥对（私钥仅返回一次，不落盘）
// @Tags ssh
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ssh/keys/generate [post]
func (h *Handler) KeyGenerate(c *gin.Context) {
	var req sshdata.GenerateKeyRequest
	_ = c.ShouldBindJSON(&req)
	kind := sshdata.KeyType(strings.ToLower(strings.TrimSpace(firstNonEmpty(req.Type, `ed25519`))))
	if !kind.Valid() {
		response.BadRequest(c, "不支持的密钥类型，仅支持 ed25519 / rsa / ecdsa")
		return
	}
	key, err := sshs.SSHGenerateKey(kind, req.Bits, strings.TrimSpace(req.Comment))
	if err != nil {
		if errors.Is(err, sshmanager.ErrInvalidInput) || strings.Contains(err.Error(), `密钥长度`) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ServerError(c, "生成密钥对失败: "+sshError(err))
		return
	}
	response.Success(c, "操作成功", sshdata.GeneratedKeyResult{Key: key})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.Compare(strings.TrimSpace(v), ``) != 0 {
			return v
		}
	}
	return ``
}

// sshError 把 service 层错误翻译为友好的中文提示。
func sshError(err error) string {
	switch {
	case errors.Is(err, sshmanager.ErrNotAvailable):
		return `当前环境未检测到 sshd（请确认已安装 openssh-server）`
	case errors.Is(err, sshmanager.ErrInvalidInput):
		return `参数不合法`
	case errors.Is(err, sshmanager.ErrNotFound):
		return `目标记录不存在，请刷新后重试`
	case errors.Is(err, sshmanager.ErrPermission):
		return `权限不足，无法修改 SSH 配置（需要 root 权限）`
	}
	return httperr.Reason(err)
}

// sinceDays 按 days 计算时间起点（登录日志过滤用）。
func sinceDays(days int) time.Time {
	return time.Now().AddDate(0, 0, -days)
}
