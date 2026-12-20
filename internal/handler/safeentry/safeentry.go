// Package safeentry 安全入口管理路由处理（需登录态）。
//
// 契约对齐新前端 frontend/management/src/api/manager/safe_entry.ts：
//   - GET  /manager/safe_entry       查看当前安全入口状态
//   - POST /manager/safe_entry       启用/禁用（{ enabled }）
//   - POST /manager/safe_entry/reset 重置路径（{ path }，空则自动生成）
package safeentry

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	"cnb.cool/liuyi178/library/response"
)

// Handler 安全入口管理处理器。
type Handler struct{}

// New 创建安全入口管理处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Get)
	g.POST(``, h.Toggle)
	g.POST(`/reset`, h.Reset)
}

// Get 当前安全入口状态。
//
// @Summary 安全入口配置
// @Description 查询安全入口开关与当前随机路径（需登录）
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/safe_entry [get]
func (h *Handler) Get(c *gin.Context) {
	response.Success(c, "操作成功", safesvc.SafeEntry.Info())
}

// Toggle 启用/禁用安全入口。
//
// @Summary 启用/禁用安全入口
// @Description 开启或关闭安全入口（登录页将只能通过随机路径访问）
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/safe_entry [post]
func (h *Handler) Toggle(c *gin.Context) {
	var req struct {
		Enabled bool `json:"enabled"` // 目标开关状态
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	info, err := safesvc.SafeEntry.SetEnabled(req.Enabled)
	if err != nil {
		httperr.Failure(c, "设置安全入口失败", err)
		return
	}
	response.Success(c, "操作成功", info)
}

// Reset 重置安全入口路径（path 为空时自动生成新路径）。
//
// @Summary 重置安全入口路径
// @Description 重新生成随机入口路径，或使用自定义路径（仅小写字母与数字，长度 6-32 位）
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/safe_entry/reset [post]
func (h *Handler) Reset(c *gin.Context) {
	var req struct {
		Path string `json:"path"` // 校验用的入口路径
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	var (
		info safesvc.SafeEntryInfo
		err  error
	)
	if strings.Compare(req.Path, ``) == 0 {
		info, err = safesvc.SafeEntry.Generate()
	} else {
		info, err = safesvc.SafeEntry.SetPath(req.Path)
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}
