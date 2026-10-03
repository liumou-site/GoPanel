// docker_compose_handlers.go 编排项目增强接口：文件保存 / 日志 / 环境变量 / 目录浏览。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
)

// ComposeSaveRequest 保存编排文件请求。
type ComposeSaveRequest struct {
	Name    string `json:"name"`    // 编排项目名（唯一标识）
	Content string `json:"content"` // compose YAML 文件完整内容
	// Force 强制拉取新镜像并重建容器：创建任务中心后台任务（逐镜像拉取 +
	// docker compose up -d --force-recreate），立即返回 task_id 供前端
	// 弹窗与任务中心轮询实时进度。
	Force bool `json:"force"`
}

// ComposeEnvSaveRequest 保存编排项目 .env 环境变量请求。
type ComposeEnvSaveRequest struct {
	Name    string `json:"name"`    // 编排项目名
	Content string `json:"content"` // .env 文件文本内容（KEY=VALUE 格式，# 注释保留）
}

// ComposeSave 保存编排文件（YAML 校验通过后写回宿主机配置路径）。
// force=true 时创建「更新编排」后台任务：逐镜像拉取进度可实时查看。
//
// @Summary 保存编排文件
// @Description 校验并保存编排项目的 compose YAML 文件内容；force=true 时创建后台更新任务并返回 task_id
// @Tags docker
// @Produce json
// @Param body body ComposeSaveRequest true "项目名与文件内容"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_file [put]
func (h *Handler) ComposeSave(c *gin.Context) {
	var req ComposeSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.Force {
		// 强制拉取更新：创建后台任务立即返回任务 ID（弹窗 / 任务中心轮询进度）
		view, _, err := h.svc.SaveComposeFileTask(req.Name, req.Content)
		if err != nil {
			response.ServerError(c, "创建编排更新任务失败: "+err.Error())
			return
		}
		response.OK(c, view)
		return
	}
	view, err := h.svc.SaveComposeFile(req.Name, req.Content)
	if err != nil {
		response.ServerError(c, "保存编排文件失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeLogs 编排项目日志（按容器分节聚合）。
//
// @Summary 编排项目日志
// @Description 返回编排项目下所有容器的日志（每个容器取末尾 tail 行）
// @Tags docker
// @Produce json
// @Param name query string true "项目名"
// @Param tail query int false "每容器返回末尾行数（默认 200）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_logs [get]
func (h *Handler) ComposeLogs(c *gin.Context) {
	name := c.Query("name")
	if name == `` {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.ComposeLogs(name, intQuery(c, "tail", 200))
	if err != nil {
		response.ServerError(c, "读取编排日志失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeEnv 编排项目 .env 环境变量（项目级，来自 compose 文件同目录的 .env）。
//
// @Summary 编排项目环境变量
// @Description 读取编排项目 compose 文件同目录下的 .env 文件内容（KEY=VALUE 文本）
// @Tags docker
// @Produce json
// @Param name query string true "项目名"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_env [get]
func (h *Handler) ComposeEnv(c *gin.Context) {
	name := c.Query("name")
	if name == `` {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.ComposeEnv(name)
	if err != nil {
		response.ServerError(c, "读取环境变量失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeEnvSave 保存编排项目的 .env 环境变量文件（KEY=VALUE 文本）。
//
// @Summary 保存编排项目环境变量
// @Description 将编辑后的文本写回 compose 文件同目录下的 .env（# 注释原样保留）
// @Tags docker
// @Produce json
// @Param body body ComposeEnvSaveRequest true "项目名与文本内容"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_env [put]
func (h *Handler) ComposeEnvSave(c *gin.Context) {
	var req ComposeEnvSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.SaveComposeEnv(req.Name, req.Content)
	if err != nil {
		response.ServerError(c, "保存环境变量失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeDir 浏览编排项目所在目录（列出文件与子目录，隐藏文件除外）。
//
// @Summary 编排项目目录浏览
// @Description 列出编排项目目录（compose 文件所在目录）下的文件与子目录，sub 为相对子路径
// @Tags docker
// @Produce json
// @Param name query string true "项目名"
// @Param sub query string false "相对子路径（默认为项目目录根）"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_dir [get]
func (h *Handler) ComposeDir(c *gin.Context) {
	name := c.Query("name")
	if name == `` {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.ListComposeDir(name, c.Query("sub"))
	if err != nil {
		response.ServerError(c, "读取编排目录失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeFileRead 读取编排项目目录下指定相对路径的文本文件（只读查看）。
//
// @Summary 读取编排目录下文件
// @Description 读取编排项目目录下指定相对路径的文本文件内容（大小受限）
// @Tags docker
// @Produce json
// @Param name query string true "项目名"
// @Param sub query string true "相对文件路径"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_file_read [get]
func (h *Handler) ComposeFileRead(c *gin.Context) {
	name := c.Query("name")
	if name == `` {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	sub := c.Query("sub")
	if sub == `` {
		response.BadRequest(c, "sub 参数不能为空")
		return
	}
	view, err := h.svc.ReadComposeFile(name, sub)
	if err != nil {
		response.ServerError(c, "读取文件失败: "+err.Error())
		return
	}
	response.OK(c, view)
}

// ComposeDirHost 返回编排项目目录的宿主机绝对路径（供前端跳转文件管理）。
//
// @Summary 编排项目目录路径
// @Description 返回编排项目 compose 文件所在目录的宿主机绝对路径（未找到返回空串）
// @Tags docker
// @Produce json
// @Param name query string true "项目名"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/compose_dir_host [get]
func (h *Handler) ComposeDirHost(c *gin.Context) {
	name := c.Query("name")
	if name == `` {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	dir, err := h.svc.ComposeDirHost(name)
	if err != nil {
		response.ServerError(c, "定位编排目录失败: "+err.Error())
		return
	}
	response.OK(c, gin.H{"dir": dir})
}
