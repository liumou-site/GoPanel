// compose_handlers.go 编排项目增强接口：创建 / 文件保存 / 日志 / 环境变量 / 目录浏览。
package container

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	containermodel "cnb.cool/liumou178/GoPanel/internal/model/container"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"github.com/gin-gonic/gin"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// ComposeCreate 创建自定义编排（参考 1Panel 的编辑器创建）：校验通过后
// 创建后台任务——建目录写入编排文件 → 解析镜像清单 → 逐镜像拉取（实时
// 进度）→ docker compose up -d，立即返回 task_id 供弹窗与任务中心轮询。
// 编排文件落盘于面板工作目录 data/compose/<项目名>/docker-compose.yml。
//
// @Summary 创建自定义编排
// @Description 校验项目名与 YAML 后创建后台任务（写文件 + 拉取镜像 + 启动服务），返回 task_id
// @Tags container
// @Accept json
// @Produce json
// @Param body body ComposeCreateRequest true "项目名与编排内容"
// @Success 200 {object} response.Response "操作成功（返回 task_id）"
// @Failure 400 {object} response.Response "项目名不合法 / 重名 / YAML 语法错误"
// @Failure 409 {object} response.Response "同名编排任务进行中"
// @Router /manager/container/compose_create [post]
func (h *Handler) ComposeCreate(c *gin.Context) {
	var req ComposeCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	taskID, err := h.svc.CreateComposeWithOptions(containersvc.ComposeCreateOptions{
		Name:      req.Name,
		Content:   req.Content,
		Endpoint:  req.Endpoint,
		Engine:    req.Engine,
		Variables: req.Variables,
	})
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskNameStartResponse{Name: strings.TrimSpace(req.Name), TaskID: taskID})
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, "同名编排任务正在进行中，请稍后再试")
	default:
		response.BadRequest(c, "创建编排失败: "+err.Error())
	}
}

// ComposeSave 保存编排文件（YAML 校验通过后写回宿主机配置路径）。
// force=true 时创建「更新编排」后台任务：逐镜像拉取进度可实时查看。
//
// @Summary 保存编排文件
// @Description 校验并保存编排项目的 compose YAML 文件内容；force=true 时创建后台更新任务并返回 task_id
// @Tags container
// @Produce json
// @Param body body ComposeSaveRequest true "项目名与文件内容"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_file [put]
func (h *Handler) ComposeSave(c *gin.Context) {
	var req ComposeSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.Force {
		// 强制拉取更新：创建后台任务立即返回任务 ID（弹窗 / 任务中心轮询进度）
		view, _, err := h.svc.SaveComposeFileTaskAt(req.Name, req.Content, req.Endpoint)
		if err != nil {
			httperr.Internal(c, err)
			return
		}
		response.Success(c, "操作成功", view)
		return
	}
	view, err := h.svc.SaveComposeFileAt(req.Name, req.Content, req.Endpoint)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ComposeLogs 编排项目日志（一次性聚合；实时追踪走 log_stream WebSocket）。
//
// @Summary 编排项目日志
// @Description 聚合编排项目下所有容器的日志（每行带 [容器名] 前缀；支持末尾行数、时间范围与时间戳）
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Param tail query int false "每容器返回末尾行数（0=全部，默认 200，上限 10000）"
// @Param since query string false "起始时间：all/24h/4h/1h/10m、RFC3339 或 Unix 秒"
// @Param until query string false "截止时间：RFC3339 或 Unix 秒"
// @Param timestamps query bool false "是否显示守护进程时间戳"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_logs [get]
func (h *Handler) ComposeLogs(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	q := logQueryFromQuery(c, `compose`, name)
	q.Endpoint = c.Query(`endpoint`)
	view, err := h.svc.ComposeLogs(q)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ComposeDelete 删除编排项目（容器清理 + 删除编排文件，可选删除编排目录与镜像）。
//
// @Summary 删除编排
// @Description 停止并删除项目下所有容器（等效 docker compose stop + rm，总是执行）；remove_files=1 时删除编排配置文件（面板管理的编排默认删除，外部编排默认保留）；面板管理的编排可勾选一并删除编排目录（目录必须位于面板工作目录内）；remove_images=1 时同时删除编排声明的镜像（仍被其他容器使用的自动保留）
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Param remove_files query int false "1=同时删除编排配置文件（外部编排默认 0 保留）"
// @Param remove_dir query int false "1=同时删除编排目录（仅面板管理的编排）"
// @Param remove_images query int false "1=同时删除编排关联镜像（仍被其他容器使用的自动保留）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_delete [post]
func (h *Handler) ComposeDelete(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	removeFiles := strings.Compare(c.Query("remove_files"), `1`) == 0
	removeDir := strings.Compare(c.Query("remove_dir"), `1`) == 0
	removeImages := strings.Compare(c.Query("remove_images"), `1`) == 0
	if err := h.svc.ComposeDeleteWithOptions(containersvc.ComposeDeleteOptions{
		Project:      name,
		RemoveFiles:  removeFiles,
		RemoveDir:    removeDir,
		RemoveImages: removeImages,
		Endpoint:     c.Query(`endpoint`),
	}); err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// ComposeDir 浏览编排项目所在目录（列出文件与子目录，隐藏文件除外）。
//
// @Summary 编排项目目录浏览
// @Description 列出编排项目目录（compose 文件所在目录）下的文件与子目录，sub 为相对子路径
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Param sub query string false "相对子路径（默认为项目目录根）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_dir [get]
func (h *Handler) ComposeDir(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.ListComposeDirAt(name, c.Query("sub"), c.Query(`endpoint`))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ComposeFileRead 读取编排项目目录下指定相对路径的文本文件（只读查看）。
//
// @Summary 读取编排目录下文件
// @Description 读取编排项目目录下指定相对路径的文本文件内容（大小受限）
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Param sub query string true "相对文件路径"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_file_read [get]
func (h *Handler) ComposeFileRead(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	sub := c.Query("sub")
	if strings.Compare(sub, ``) == 0 {
		response.BadRequest(c, "sub 参数不能为空")
		return
	}
	view, err := h.svc.ReadComposeFileAt(name, sub, c.Query(`endpoint`))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ComposeDirHost 返回编排项目目录的宿主机绝对路径（供前端跳转文件管理）。
//
// @Summary 编排项目目录路径
// @Description 返回编排项目 compose 文件所在目录的宿主机绝对路径（未找到返回空串）
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_dir_host [get]
func (h *Handler) ComposeDirHost(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	dir, err := h.svc.ComposeDirHostAt(name, c.Query(`endpoint`))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", containermodel.ComposeDirResponse{Dir: dir})
}
