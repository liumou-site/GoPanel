// Package hostallowlist 访问 URL 白名单管理路由处理（需登录态）。
//
// 契约对齐新前端 frontend/management/src/api/host_allowlist.ts：
//   - GET  /manager/host-allowlist      查看当前白名单配置
//   - POST /manager/host-allowlist      保存白名单（{ enabled, hosts }）
package hostallowlist

import (
	"github.com/gin-gonic/gin"

	hostsvc "cnb.cool/liumou178/GoPanel/internal/service/hostallowlist"
	"cnb.cool/liuyi178/library/response"
)

// Handler 访问白名单管理处理器。
type Handler struct{}

// New 创建访问白名单管理处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Get)
	g.POST(``, h.Save)
}

// Get 当前访问白名单配置。
//
// @Summary 访问白名单配置
// @Description 查询访问 URL 白名单开关与白名单主机列表（需登录）
// @Tags host_allowlist
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/host-allowlist [get]
func (h *Handler) Get(c *gin.Context) {
	response.Success(c, "操作成功", hostsvc.Svc.Get())
}

// Save 保存访问白名单配置（开关 + 主机列表一次性提交）。
//
// @Summary 保存访问白名单
// @Description 开启后仅白名单 Host 与回环地址可访问面板，其余来源返回 403
// @Tags host_allowlist
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /manager/host-allowlist [post]
func (h *Handler) Save(c *gin.Context) {
	var req struct {
		Enabled bool     `json:"enabled"` // 是否启用
		Hosts   []string `json:"hosts"`   // 白名单主机（域名 / IP，支持 *. 前缀通配）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	cfg, err := hostsvc.Svc.Save(req.Enabled, req.Hosts)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", cfg)
}
