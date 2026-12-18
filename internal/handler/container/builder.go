// builder.go Docker Buildx 构建器管理接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	"cnb.cool/liuyi178/library/response"
)

// builderNameRequest 构建器操作请求体（使用构建器名称定位实例）。
type builderNameRequest struct {
	Name string `json:"name"`
}

// requireBuilderManagement 构建器管理仅支持 Docker 引擎，服务端同样拦截非 Docker 引擎。
func requireBuilderManagement(c *gin.Context) bool {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil {
		response.BadRequest(c, `容器引擎未确定：`+err.Error())
		return false
	}
	if !strings.EqualFold(kind, settingsdata.KindDocker) {
		response.BadRequest(c, `当前容器引擎为 `+containersettings.KindLabel(kind)+
			`：构建器管理仅支持 Docker 引擎`)
		return false
	}
	return true
}

// builderError 统一返回构建器操作错误：透传 service/CLI 原始错误信息给前端展示。
func builderError(c *gin.Context, err error) {
	_ = c.Error(err)
	response.BadRequest(c, err.Error())
}

// Builders 查询构建器列表。
//
// @Summary 构建器列表
// @Description 返回 Docker Buildx 构建器实例、当前选中标记、节点状态与平台信息
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "当前引擎不支持或构建器命令失败（message 透传实际原因）"
// @Router /manager/container/builders [get]
func (h *Handler) Builders(c *gin.Context) {
	if !requireBuilderManagement(c) {
		return
	}
	rows, err := h.svc.ListBuilders()
	if err != nil {
		builderError(c, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// BuilderCreate 创建构建器。
//
// @Summary 创建构建器
// @Description 创建 Docker Buildx 构建器实例，可指定驱动、端点、节点、平台、驱动选项、BuildKit 参数、镜像加速地址，并选择是否设为当前构建器或创建后启动
// @Tags container
// @Accept json
// @Produce json
// @Param body body containersvc.BuilderCreateInput true "构建器配置"
// @Success 200 {object} response.Response "操作成功（data.name 为构建器名称）"
// @Failure 400 {object} response.Response "参数不合法或构建器命令失败（message 透传实际原因）"
// @Router /manager/container/builder_create [post]
func (h *Handler) BuilderCreate(c *gin.Context) {
	if !requireBuilderManagement(c) {
		return
	}
	var req containersvc.BuilderCreateInput
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	name, err := h.svc.CreateBuilder(&req)
	if err != nil {
		builderError(c, err)
		return
	}
	response.Success(c, "操作成功", containerdata.BuilderCreateResponse{Name: name})
}

// BuilderUse 切换当前构建器。
//
// @Summary 设置当前构建器
// @Description 将指定构建器设为 Docker Buildx 当前默认构建器
// @Tags container
// @Accept json
// @Produce json
// @Param body body builderNameRequest true "构建器名称"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法或切换失败（message 透传实际原因）"
// @Router /manager/container/builder_use [post]
func (h *Handler) BuilderUse(c *gin.Context) {
	h.builderNameAction(c, "use", h.svc.UseBuilder)
}

// BuilderBootstrap 启动构建器。
//
// @Summary 启动构建器
// @Description 通过 docker buildx inspect --bootstrap 启动指定构建器节点
// @Tags container
// @Accept json
// @Produce json
// @Param body body builderNameRequest true "构建器名称"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法或启动失败（message 透传实际原因）"
// @Router /manager/container/builder_bootstrap [post]
func (h *Handler) BuilderBootstrap(c *gin.Context) {
	h.builderNameAction(c, "bootstrap", h.svc.BootstrapBuilder)
}

// BuilderStop 停止构建器。
//
// @Summary 停止构建器
// @Description 停止指定构建器实例
// @Tags container
// @Accept json
// @Produce json
// @Param body body builderNameRequest true "构建器名称"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法或停止失败（message 透传实际原因）"
// @Router /manager/container/builder_stop [post]
func (h *Handler) BuilderStop(c *gin.Context) {
	h.builderNameAction(c, "stop", h.svc.StopBuilder)
}

// BuilderRemove 删除构建器。
//
// @Summary 删除构建器
// @Description 删除指定构建器实例（force 确认由前端二次确认承担）
// @Tags container
// @Accept json
// @Produce json
// @Param body body builderNameRequest true "构建器名称"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法或删除失败（message 透传实际原因）"
// @Router /manager/container/builder_remove [post]
func (h *Handler) BuilderRemove(c *gin.Context) {
	h.builderNameAction(c, "remove", h.svc.RemoveBuilder)
}

// BuilderPrune 清理指定构建器的构建缓存。
//
// @Summary 清理构建器缓存
// @Description 清理指定构建器实例的 BuildKit 构建缓存，返回 CLI 原始输出
// @Tags container
// @Accept json
// @Produce json
// @Param body body builderNameRequest true "构建器名称"
// @Success 200 {object} response.Response "操作成功（data.output 为清理输出）"
// @Failure 400 {object} response.Response "参数不合法或清理失败（message 透传实际原因）"
// @Router /manager/container/builder_prune [post]
func (h *Handler) BuilderPrune(c *gin.Context) {
	if !requireBuilderManagement(c) {
		return
	}
	var req builderNameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	out, err := h.svc.PruneBuilder(req.Name)
	if err != nil {
		builderError(c, err)
		return
	}
	response.Success(c, "操作成功", containerdata.BuilderPruneResponse{Output: out})
}

// builderNameAction 解析名称请求体并调用对应构建器操作。
func (h *Handler) builderNameAction(c *gin.Context, action string, fn func(string) error) {
	if !requireBuilderManagement(c) {
		return
	}
	var req builderNameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := fn(req.Name); err != nil {
		builderError(c, err)
		return
	}
	response.Success(c, "操作成功", containerdata.BuilderActionResponse{Action: action, Name: req.Name})
}
