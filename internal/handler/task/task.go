// Package task 任务中心域 gin 路由处理：列表 / 详情 / 取消 / 删除 / 运行计数。
package task

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// Handler 任务中心路由处理器
type Handler struct {
	svc *tasksvc.Service
}

// New 创建处理器
func New(svc *tasksvc.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.List)
	g.GET(`running-count`, h.RunningCount)
	g.GET(`/:id`, h.Get)
	g.GET(`/:id/logs`, h.Logs)
	g.POST(`/:id/download_ticket`, h.DownloadTicket)
	g.POST(`/:id/cancel`, h.Cancel)
	g.POST(`/:id/force-stop`, h.ForceStop)
	g.DELETE(`/:id`, h.Delete)
}

// RegisterPublic 注册免登录下载路由（一次性短时效票据鉴权）。
// 浏览器原生下载无法携带 Authorization 头，不能挂在登录组。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`/:id/download`, h.Download)
}

// taskParam 读取路径中的任务 ID
func taskParam(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "参数错误")
		return ``, false
	}
	return id, true
}

// taskError 任务域错误统一提示
func taskError(err error) string {
	if errors.Is(err, berrors.ErrNotFound) {
		return `任务不存在，请刷新后重试`
	}
	if errors.Is(err, tasksvc.ErrTaskRunning) || errors.Is(err, tasksvc.ErrForceStopUnsupported) {
		return err.Error()
	}
	return err.Error()
}

// List 分页查询任务列表。
//
// @Summary 任务中心列表
// @Description 分页查询后台任务（不含日志正文，详情接口返回日志）
// @Tags task
// @Produce json
// @Param type query string false "任务分组（app / upgrade）"
// @Param status query string false "状态筛选（running / success / failed / canceled）"
// @Param keyword query string false "任务名关键字"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /tasks [get]
func (h *Handler) List(c *gin.Context) {
	query := &taskdata.QueryRequest{
		Type:    c.Query("type"),
		Status:  c.Query("status"),
		Keyword: c.Query("keyword"),
	}
	query.ParsePage(c.Query("page"), c.Query("size"))
	rows, total, err := h.svc.List(query)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询任务列表失败")
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// Get 任务详情（含日志）。
//
// @Summary 任务详情
// @Description 按 ID 查询任务详情与过程日志（前端轮询此接口展示实时进度）
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "任务不存在"
// @Router /tasks/{id} [get]
func (h *Handler) Get(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	m, err := h.svc.Get(id)
	if err != nil {
		response.NotFound(c, taskError(err))
		return
	}
	response.Success(c, "操作成功", m)
}

// Logs 读取任务日志（实时进度）。
//
// 与详情接口分开：详情返回任务状态（含渲染后的日志），本接口只回日志文本，
// 供前端在任务运行中高频轮询 —— 拉取超大镜像 / 解包大归档时，
// 直接读任务日志文件即可实时渲染进度，不必等任务结束。
//
// @Summary 任务日志
// @Description 读取任务日志文件（<任务ID>_<类型>.task）内容，供前端实时渲染进度
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Param offset query int false "增量偏移（首次不传）"
// @Success 200 {object} response.Response "操作成功（logs 为日志文本；offset/size/reset 用于增量轮询）"
// @Failure 404 {object} response.Response "任务不存在"
// @Router /tasks/{id}/logs [get]
func (h *Handler) Logs(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	offset := int64(-1)
	if raw := c.Query("offset"); strings.Compare(raw, ``) != 0 {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			response.BadRequest(c, "offset 参数错误")
			return
		}
		offset = v
	}
	chunk, err := h.svc.LogsPage(id, offset)
	if err != nil {
		response.NotFound(c, taskError(err))
		return
	}
	response.Success(c, "操作成功", chunk)
}

// Cancel 取消运行中的任务。
//
// @Summary 取消任务
// @Description 取消运行中的任务（在步骤边界生效）
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /tasks/{id}/cancel [post]
func (h *Handler) Cancel(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	if err := h.svc.Cancel(id); err != nil {
		response.BadRequest(c, taskError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// ForceStop 强制终止运行中的任务。
//
// @Summary 强制终止任务
// @Description 强制终止运行中的**无害任务**（安装类等 openForceStop 任务）：立即取消上下文，
// @Description 进行中的外部命令与镜像拉取会被就地结束，不等当前步骤跑完。
// @Description 面板升级等中途终止会留下半成品状态的任务不允许强制终止。
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "任务不支持强制终止 / 未在执行"
// @Router /tasks/{id}/force-stop [post]
func (h *Handler) ForceStop(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	if err := h.svc.ForceStop(id); err != nil {
		response.BadRequest(c, taskError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// Delete 删除任务记录。
//
// @Summary 删除任务记录
// @Description 删除已结束的任务记录（运行中不可删除）
// @Tags task
// @Produce json
// @Param id path string true "任务ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /tasks/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	id, ok := taskParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(id); err != nil {
		response.BadRequest(c, taskError(err))
		return
	}
	response.Success(c, "操作成功", nil)
}

// RunningCount 运行中的任务数。
//
// @Summary 运行中任务数
// @Description 统计运行中的任务数（角标展示）
// @Tags task
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /tasks/running-count [get]
func (h *Handler) RunningCount(c *gin.Context) {
	count, err := h.svc.RunningCount()
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询运行中任务数失败")
		return
	}
	response.Success(c, "操作成功", taskdata.RunningTaskCountResponse{Count: count})
}
