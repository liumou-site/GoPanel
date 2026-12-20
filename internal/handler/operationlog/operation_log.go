// Package operationlog 操作日志域 gin 路由处理。
//
// 只读为主：列表 + 筛选项元数据 + 按天/分类清理。
// 没有「新增」「修改」接口 —— 审计日志一旦可被改写就失去意义；
// 唯一的写动作是清理（按保留天数删除历史），且清理本身也会留痕。
package operationlog

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	opdata "cnb.cool/liumou178/GoPanel/internal/model/operationlog"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	opsvc "cnb.cool/liumou178/GoPanel/internal/service/operationlog"
	"cnb.cool/liuyi178/library/response"
)

// Handler 操作日志路由处理器。
type Handler struct{ svc *opsvc.Service }

// New 创建操作日志处理器。
func New(svc *opsvc.Service) *Handler {
	if svc == nil {
		svc = opsvc.Svc()
	}
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.GET(`meta`, h.Meta)
	g.DELETE(``, h.Clean)
}

// Index 操作日志列表。
//
// @Summary 操作日志列表
// @Description 分页返回操作日志（操作记录 / 登录事件 / 访问拦截），支持按分类、动作、账号、IP、路径关键字、成功标记与日期过滤
// @Tags operation_log
// @Produce json
// @Param category query string false "事件分类 write/login/block"
// @Param action query string false "动作标识"
// @Param username query string false "操作账号"
// @Param ip query string false "来源 IP"
// @Param path query string false "路径关键字"
// @Param success query string false "成功 Y/N"
// @Param day query string false "日期 YYYY-MM-DD"
// @Param page query int false "页码"
// @Param size query int false "每页条数"
// @Success 200 {object} response.Response "操作成功"
// @Router /operation-log [get]
func (h *Handler) Index(c *gin.Context) {
	params := &opdata.ListParams{
		Category: strings.TrimSpace(c.Query(`category`)),
		Action:   strings.TrimSpace(c.Query(`action`)),
		Username: strings.TrimSpace(c.Query(`username`)),
		IP:       strings.TrimSpace(c.Query(`ip`)),
		Path:     strings.TrimSpace(c.Query(`path`)),
		Success:  strings.TrimSpace(c.Query(`success`)),
		Day:      strings.TrimSpace(c.Query(`day`)),
		Page:     atoi(c.Query(`page`)),
		Size:     atoi(c.Query(`size`)),
	}
	res, err := h.svc.List(params)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询操作日志失败", err)
		return
	}
	response.Success(c, "操作成功", res)
}

// Meta 筛选项元数据（分类与动作的中文名，前端筛选控件用）。
//
// @Summary 操作日志筛选项
// @Description 返回事件分类与动作标识的取值及中文名，供前端筛选控件与文案映射
// @Tags operation_log
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /operation-log/meta [get]
func (h *Handler) Meta(c *gin.Context) {
	response.Success(c, "操作成功", opdata.MetaResponse{
		Categories: opsvc.CategoryOptions(),
		Actions:    opsvc.ActionOptions(),
	})
}

// Clean 清理历史操作日志。
//
// @Summary 清理操作日志
// @Description 按保留天数删除历史日志（默认保留 30 天），可只清理指定分类；all=true 时清空全部。清理动作本身会写入一条审计记录
// @Tags operation_log
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /operation-log [delete]
func (h *Handler) Clean(c *gin.Context) {
	var req opdata.CleanRequest
	// DELETE 允许不带请求体（默认按保留天数清理），绑定失败不阻断
	_ = c.ShouldBindJSON(&req)
	operator := c.GetString(middleware.CtxUserID)
	res, err := h.svc.Clean(&req, operator, c.ClientIP())
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "清理操作日志失败", err)
		return
	}
	response.Success(c, "操作成功", res)
}

// atoi 宽松解析查询串整数（非法值按 0 处理，交由 Normalize 补默认）。
func atoi(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 0 {
		return 0
	}
	return v
}
