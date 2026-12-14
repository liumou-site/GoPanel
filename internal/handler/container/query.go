// 容器/镜像/网络/卷查询与容器生命周期操作。
package container

import (
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liuyi178/library/response"
)

// intQuery 读取整型查询参数（非法或缺失返回 def）。
func intQuery(c *gin.Context, key string, def int) int {
	if v := params.Int(c, key, 0); v > 0 {
		return v
	}
	return def
}

// Info Docker 系统信息。
//
// @Summary Docker 概览
// @Description 返回 Docker 引擎信息与资源统计（容器/镜像/网络/卷数量）
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/info [get]
func (h *Handler) Info(c *gin.Context) {
	info, err := h.svc.Info()
	if err != nil {
		_ = c.Error(err)
		// 引擎未确定（如多引擎未显式选择默认引擎）等原因要透出可处置的指引，
		// 不能笼统报「连接失败」误导排查。
		response.ServerError(c, "连接容器引擎失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// InfoRefresh 显式刷新 Docker 概览（同步采集一次），供用户手动点击刷新使用。
//
// @Summary 刷新 Docker 概览
// @Description 同步采集一次引擎静态信息与动态统计并更新内存缓存，返回最新概览
// @Tags container
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/info/refresh [post]
func (h *Handler) InfoRefresh(c *gin.Context) {
	info, err := h.svc.RefreshInfo()
	if err != nil {
		_ = c.Error(err)
		// 引擎未确定（如多引擎未显式选择默认引擎）等原因要透出可处置的指引，
		// 不能笼统报「连接失败」误导排查。
		response.ServerError(c, "连接容器引擎失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// Containers 容器列表。
//
// @Summary 容器列表
// @Description 聚合本机全部 Docker API 兼容引擎的容器，支持按名称、状态与引擎筛选；每条带 engine/owner 归属
// @Tags container
// @Produce json
// @Param all query bool false "是否包含已停止容器"
// @Param name query string false "容器名称关键字"
// @Param status query string false "容器状态(running/paused/exited/created/dead)"
// @Param engine query string false "引擎类型筛选：docker/kiri/podman/nerdctl/lxc；留空为全部"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/containers [get]
func (h *Handler) Containers(c *gin.Context) {
	result, err := h.svc.ListContainersResultFiltered(c.Query("name"), strings.Compare(c.Query("all"), `1`) == 0, c.Query("status"), c.Query("engine"))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询容器列表失败："+err.Error())
		return
	}
	h.svc.FillContainerEgress(result.Items)
	response.Success(c, "操作成功", result)
}

// ContainerAction 容器操作（start / stop / restart / pause / unpause / kill / remove）。
//
// @Summary 容器操作
// @Description 对容器执行生命周期操作；stop/kill 可指定超时与信号
// @Tags container
// @Produce json
// @Param id query string true "容器 ID 或名称"
// @Param action query string true "动作：start/stop/restart/pause/unpause/kill/remove"
// @Param timeout query int false "停止等待秒数（-1 表示不强制超时，0 表示引擎默认）"
// @Param signal query string false "停止或 kill 信号，如 SIGTERM / SIGKILL"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_action [post]
func (h *Handler) ContainerAction(c *gin.Context) {
	id, action := c.Query("id"), c.Query("action")
	if strings.Compare(id, ``) == 0 || strings.Compare(action, ``) == 0 {
		response.BadRequest(c, "id 与 action 参数不能为空")
		return
	}
	timeout := 0
	if raw := strings.TrimSpace(c.Query("timeout")); strings.Compare(raw, ``) != 0 {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			response.BadRequest(c, "timeout 必须是整数")
			return
		}
		timeout = parsed
	}
	if err := h.svc.ContainerActionWithOptions(containerdata.ContainerActionOptions{
		Ref: id, Action: action, TimeoutSeconds: timeout, Signal: c.Query("signal"),
	}); err != nil {
		response.ServerError(c, "容器操作失败: "+err.Error())
		return
	}
	switch strings.ToLower(action) {
	case `start`, `stop`, `restart`, `kill`:
		// 启停 / 强制终止会改变容器 IP / 运行态：重放或清理出站隔离规则。
		h.svc.SyncContainerEgress(id)
	case `remove`:
		h.svc.DropContainerEgress(id)
	}
	response.Success(c, "操作成功", nil)
}

// ContainerLogs 容器日志（一次性拉取；实时追踪走 log_stream WebSocket）。
//
// @Summary 容器日志
// @Description 返回指定容器的日志（支持末尾行数、时间范围与时间戳；truncated 表示因大小上限截断）
// @Tags container
// @Produce json
// @Param id query string true "容器ID或名称"
// @Param tail query int false "返回末尾行数（0=全部，默认 200，上限 10000）"
// @Param since query string false "起始时间：all/24h/4h/1h/10m、RFC3339 或 Unix 秒"
// @Param until query string false "截止时间：RFC3339 或 Unix 秒"
// @Param timestamps query bool false "是否显示守护进程时间戳"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/container_logs [get]
func (h *Handler) ContainerLogs(c *gin.Context) {
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	view, err := h.svc.ContainerLogs(logQueryFromQuery(c, `container`, id))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "读取容器日志失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// Images 镜像列表。
//
// @Summary 镜像列表
// @Description 聚合本机全部 Docker API 兼容引擎的镜像（含标签、大小与创建时间），每条带 engine/owner 归属；支持标签关键字、悬空镜像与引擎筛选
// @Tags container
// @Produce json
// @Param name query string false "标签关键字，留空为全部"
// @Param dangling query string false "悬空筛选：true=仅悬空镜像（未打标签）/ false=仅已打标签，留空为全部"
// @Param engine query string false "引擎类型筛选：docker/kiri/podman/nerdctl；留空为全部"
// @Param endpoint query string false "指定目标引擎端点；留空聚合全部兼容引擎（创建容器弹窗按目标引擎传入）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/images [get]
func (h *Handler) Images(c *gin.Context) {
	rows, err := h.svc.ListImagesAggregated(c.Query("endpoint"), c.Query("name"), c.Query("dangling"), c.Query("engine"))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询镜像列表失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// ImageRemove 删除镜像。
//
// @Summary 删除镜像
// @Description 按 ID 删除指定引擎上的镜像（支持强制删除）
// @Tags container
// @Produce json
// @Param id query string true "镜像 ID"
// @Param endpoint query string false "目标引擎端点；聚合列表按行传入"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/image_remove [post]
func (h *Handler) ImageRemove(c *gin.Context) {
	id := c.Query("id")
	if strings.Compare(id, ``) == 0 {
		response.BadRequest(c, "id 参数不能为空")
		return
	}
	if err := h.svc.RemoveImageAt(c.Query("endpoint"), id); err != nil {
		response.ServerError(c, "删除镜像失败")
		return
	}
	response.Success(c, "操作成功", nil)
}

// Networks 网络列表。
//
// @Summary 网络列表
// @Description 聚合全部 Docker 兼容引擎的网络列表（含子网、归属引擎与已接入容器数）；degraded 列出本轮不可达引擎
// @Tags container
// @Produce json
// @Param endpoint query string false "目标引擎端点；留空时聚合全部 Docker 兼容引擎"
// @Param engine query string false "引擎类型筛选：docker/kiri/podman/nerdctl；留空为设置中的可见引擎"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/networks [get]
func (h *Handler) Networks(c *gin.Context) {
	// 网络列表用于安装向导等实时选择场景：禁止浏览器/代理缓存，删除或新增
	// 网络后下一次请求必须反映引擎当前状态。
	c.Header(`Cache-Control`, `no-store`)
	rows, degraded, err := h.svc.ListNetworksAggregated(c.Query("endpoint"), c.Query("engine"))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询网络列表失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", containersvc.NetworkListResult{Items: rows, Degraded: degraded})
}

// Volumes 卷列表。
//
// @Summary 卷列表
// @Description 聚合全部 Docker 兼容引擎的卷列表（含归属引擎、占用空间与引用容器数）；degraded 列出本轮不可达引擎
// @Tags container
// @Produce json
// @Param endpoint query string false "目标引擎端点；留空时聚合全部 Docker 兼容引擎"
// @Param engine query string false "引擎类型筛选：docker/kiri/podman/nerdctl；留空为设置中的可见引擎"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/volumes [get]
func (h *Handler) Volumes(c *gin.Context) {
	rows, degraded, err := h.svc.ListVolumesAggregated(c.Query("endpoint"), c.Query("engine"))
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询卷列表失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", containersvc.VolumeListResult{Items: rows, Degraded: degraded})
}
