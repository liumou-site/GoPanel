// Package setup 安装向导 gin 路由处理。
//
// 数据库已由启动阶段连接并迁移，向导仅需两步：
//   - GET  /api/setup/state  查询安装状态（是否已有管理员账号）
//   - POST /api/setup/admin  创建管理员账号，完成安装
//
// 路由前缀说明（ISSUE #161）：安装向导的公开接口必须挂在 /api 下，
// 与前端 `client.ts`（baseURL = /api）以及「安全入口中间件只兜 /api」
// 的既有约定一致。历史实现把向导注册在裸 /setup，导致前端
// POST /api/setup/admin 全部 404，故此处统一走 /api/setup。
package setup

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/middleware"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	safesvc "cnb.cool/liumou178/GoPanel/internal/service/safeentry"
	setupsvc "cnb.cool/liumou178/GoPanel/internal/service/setup"
	"cnb.cool/liuyi178/library/response"
)

// adminRequest 管理员设置请求体（对齐新前端 SetupAdminParams：admin_user/admin_pass）。
type adminRequest struct {
	AdminUser string `json:"admin_user" binding:"required"` // 管理员用户名（字母/数字/下划线/短横线/点/@，≤32 位）
	AdminPass string `json:"admin_pass" binding:"required"` // 管理员密码（8-64 位，需含字母/数字/符号中至少两类）
}

// setupStateResponse 安装状态响应（data 段）。
type setupStateResponse struct {
	// Installed 是否已完成安装（存在任意管理员账号即为已安装）
	Installed bool `json:"installed"`
}

// adminResponse 创建管理员成功响应（data 段）。
type adminResponse struct {
	// Message 固定为 ok，供前端确认安装提交成功
	Message string `json:"message"`
	// LoginPath 安全入口启用时的登录页路径（如 /x7k2m9qd/login），
	// 供前端安装完成后自动跳转到安全登录入口；未启用或入口未生成时为空串。
	//
	// 安全说明：入口路径仅随「安装成功」这一次性响应下发——此时调用者
	// 即正在执行安装的管理员，且安装完成后本接口即返回 409、中间件恢复
	// 入口拦截，不存在长期暴露入口的问题。
	LoginPath string `json:"loginPath"`
	// EntranceToken 安全入口随机路径段（如 x7k2m9qd），供前端写入本地记忆后
	// 自动携带 EntranceCode 头访问安装完成后的接口（如 /api/progress 轮询），
	// 避免「安装完成 → 入口立即生效 → 请求无入口被 401 拦截」的时序问题；
	// 未启用安全入口或入口未生成时为空串。
	EntranceToken string `json:"entranceToken"`
}

// progressResponse 安装进度响应（data 段，字段大写驼峰对齐前端 SetupProgress）。
type progressResponse struct {
	// TotalSize 安装总步骤数（新后端安装为即时完成，恒为 1）
	TotalSize int `json:"TotalSize"`
	// Finished 已完成步骤数（恒为 1）
	Finished int `json:"Finished"`
	// Summary 进度说明文案
	Summary string `json:"Summary"`
}

// Handler 安装向导路由处理器。
type Handler struct {
	svc *setupsvc.Service // 安装向导服务（初始化状态查询/创建管理员）
}

// New 创建安装向导处理器。
func New(svc *setupsvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（安装向导是公开接口，无需登录态，但需经过安全入口校验）。
//
// g 由调用方以 /api 为前缀传入（见 server.New），故内部路径不再重复 /api。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/setup/state`, middleware.RateLimit(60, time.Minute), h.State)
	g.POST(`/setup/admin`, middleware.RateLimit(10, time.Minute), h.Admin)
}

// State 查询安装状态。
//
// @Summary 查询安装状态
// @Description 查询系统是否已完成安装（存在任意管理员账号即为已安装），安装向导据此决定是否展示管理员设置步骤
// @Tags setup
// @Produce json
// @Success 200 {object} response.Response{data=setup.setupStateResponse} "查询成功"
// @Failure 500 {object} response.Response "查询安装状态失败"
// @Router /setup/state [get]
func (h *Handler) State(c *gin.Context) {
	installed, err := h.svc.Installed()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询安装状态失败", err)
		return
	}
	// 向导入口检查点：前端据此决定渲染安装向导还是登录页。单独打一行
	// 明确结论，「装完进不了向导」时控制台能直接看到后端给出的状态，
	// 而不必从访问日志里反推（installed=true 说明库里有用户，是残留数据
	// 而非新装；接口被安全入口拦截时另有 401 归因日志）。
	logger.Info(`安装向导状态查询`,
		zap.Bool(`installed`, installed),
		zap.String(`client_ip`, c.ClientIP()),
		zap.String(`request_id`, requestid.FromContext(c)))
	response.Success(c, "操作成功", setupStateResponse{Installed: installed})
}

// Admin 创建管理员账号（安装第二步，完成后系统即进入已安装状态）。
//
// @Summary 设置管理员并执行安装
// @Description 创建管理员账号并完成系统初始化。用户名允许字母、数字、下划线、短横线、点与 @，不超过 32 位；密码 8-64 位且需包含字母、数字、符号中的至少两类。系统已安装（存在任意用户）时返回 409，不再受理第二次安装
// @Tags setup
// @Accept json
// @Produce json
// @Param body body setup.adminRequest true "管理员账号密码"
// @Success 200 {object} response.Response{data=setup.adminResponse} "安装成功"
// @Failure 400 {object} response.Response "参数错误或密码强度不足"
// @Failure 409 {object} response.Response "用户名已经存在"
// @Router /setup/admin [post]
func (h *Handler) Admin(c *gin.Context) {
	var req adminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	// 已安装后安装接口不再受理（即使换新用户名）：由 service.Install 统一判定并返回 409；
	// 参数不合法时仍先按 400 拒绝，与既有接口契约一致。
	if err := h.svc.Install(req.AdminUser, req.AdminPass); err != nil {
		if errors.Is(err, setupsvc.ErrAlreadyInstalled) {
			response.Conflict(c, err.Error())
			return
		}
		response.BadRequest(c, err.Error())
		return
	}
	// 安装成功：安全入口启用时把登录页路径与入口 token 随响应下发
	// （仅此一次性响应携带），前端据此自动跳转到 `#/<入口>/login`，
	// 并立即用入口 token 通过安全入口校验（进度轮询等后续请求不再 401）
	loginPath := ``
	entranceToken := ``
	if info := safesvc.SafeEntry.Info(); info.Enabled && strings.Compare(info.LoginURL, ``) != 0 {
		loginPath = info.LoginURL
		entranceToken = info.Path
	}
	response.Success(c, "操作成功", adminResponse{Message: "ok", LoginPath: loginPath, EntranceToken: entranceToken})
}

// Progress 安装进度（新后端安装为即时完成，返回完成态，兼容前端轮询契约）。
//
// @Summary 安装进度
// @Description 轮询返回当前安装进度（已完成步骤数 / 总步骤数 / 状态说明）。新后端安装为即时完成，恒返回完成态，供安装向导在提交管理员后轮询至成功
// @Tags setup
// @Produce json
// @Success 200 {object} response.Response{data=setup.progressResponse} "安装已完成"
// @Router /progress [get]
func (h *Handler) Progress(c *gin.Context) {
	response.Success(c, "操作成功", progressResponse{TotalSize: 1, Finished: 1, Summary: "安装完成"})
}

// 保持 net/http 引用（Swagger 注解中的状态码语义与 handler 实现一致，
// 显式占位便于后续改为动态状态码时直接替换）。
var _ = http.StatusOK
