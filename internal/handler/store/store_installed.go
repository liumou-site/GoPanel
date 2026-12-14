// 已安装应用：列表 / 详情 / 卸载。
package store

import (
	"errors"
	"strings"

	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	storesvc "cnb.cool/liumou178/GoPanel/internal/service/store"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// Installed 已安装应用列表。
//
// @Summary 已安装应用列表
// @Description 返回已安装应用列表，筛选口径对齐应用市场
// @Tags store
// @Produce json
// @Param keyword query string false "关键字（名称 / 标识 / 简介 / 作者 / 分类模糊匹配）"
// @Param cate query string false "分类（来自应用描述，精确匹配）"
// @Param type query string false "安装类型（docker / binary / package）"
// @Param author query string false "作者 / 团队名称（精确匹配）"
// @Param run_state query string false "运行状态：running / stopped / failed / missing / unknown"
// @Param upgradable query bool false "仅返回可升级的应用（商店版本新于已安装版本）"
// @Param sort query string false "排序方式：空=安装时间倒序；name=按名称；installed=按安装时间；upgraded=可升级在前"
// @Param page query int false "页码（默认 1）"
// @Param size query int false "每页条数（默认 20）"
// @Success 200 {object} response.Response{data=[]storedata.InstalledView} "操作成功"
// @Router /store/installed [get]
func (h *Handler) Installed(c *gin.Context) {
	req := &storedata.InstalledQueryRequest{
		Page:       atoi(c, "page"),
		Size:       atoi(c, "size"),
		Keyword:    c.Query("keyword"),
		Category:   optQuery(c, "cate"),
		Type:       optQuery(c, "type"),
		Author:     optQuery(c, "author"),
		RunState:   optQuery(c, "run_state"),
		Upgradable: optBoolQuery(c, "upgradable"),
		Sort:       c.Query("sort"),
	}
	req.Normalize()
	rows, total, err := h.svc.ListInstalled(req)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询已安装应用失败")
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: req.Page, PageSize: req.Size}))
}

// InstalledCheckUpdates 创建「检测已安装应用更新」后台任务。
//
// @Summary 检查已安装应用更新
// @Description 只检测安装记录里的应用（不扫描商店仓库），绕过列表缓存重新探测
// @Description 二进制实际版本、平台最新 tag 与 Docker 镜像摘要；接口立即返回
// @Description task_id，前端轮询 /tasks/{id} 查看进度与日志
// @Tags store
// @Produce json
// @Success 200 {object} response.Response "操作成功（data.task_id 为后台任务 ID）"
// @Router /store/installed-updates/check [post]
func (h *Handler) InstalledCheckUpdates(c *gin.Context) {
	taskID, err := h.svc.CheckInstalledUpdatesTask()
	switch {
	case err == nil:
		response.Success(c, "操作成功", taskdata.TaskStartResponse{TaskID: taskID})
	case errors.Is(err, berrors.ErrInvalidInput):
		response.BadRequest(c, "暂无已安装应用，无需检测更新")
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.BadRequest(c, err.Error())
	default:
		_ = c.Error(err)
		response.ServerError(c, "创建更新检测任务失败")
	}
}

// InstalledDetail 已安装应用详情。
//
// @Summary 已安装应用详情
// @Description 按 ID 查询已安装应用详情（含端口、挂载与环境变量）
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Response{data=storesvc.StoreInstalledDetail} "操作成功"
// @Router /store/installed/{id} [get]
func (h *Handler) InstalledDetail(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	detail, err := h.svc.InstalledDetail(id)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "安装记录不存在")
			return
		}
		response.ServerError(c, "读取安装记录失败")
		return
	}
	response.Success(c, "操作成功", detail)
}

// InstalledLogs 应用容器日志。
//
// @Summary 应用日志
// @Description 按 ID 读取已安装应用的容器日志（docker compose logs，带服务名前缀），
// @Description 支持时间范围（since=all/24h/4h/1h/10m，默认 all）与时间戳（timestamps=1）筛选。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param tail query int false "末尾行数（1-1000，默认 200）"
// @Param since query string false "时间范围：all / 24h / 4h / 1h / 10m（默认 all=全部）"
// @Param timestamps query int false "是否显示时间戳（1=显示，默认不显示）"
// @Success 200 {object} response.Response{data=storesvc.StoreLogsResult} "操作成功"
// @Router /store/installed/{id}/logs [get]
func (h *Handler) InstalledLogs(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	logs, err := h.svc.StoreLogs(id, atoi(c, "tail"), c.Query("since"), atoi(c, "timestamps") == 1)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "该应用缺少编排文件，无法读取日志")
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			response.ErrorResponse(c, 500, err.Error())
		}
		return
	}
	response.Success(c, "操作成功", storesvc.StoreLogsResult{Logs: logs})
}

// InstalledPower 启动 / 停止 / 重启已安装应用。
//
// @Summary 已安装应用电源操作
// @Description 按 ID 对已安装应用执行电源操作：面板原生执行 docker compose。
// @Description start=up -d（启动或重建并启动）、stop=停止、restart=重启。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param action query string true "操作：start / stop / restart"
// @Success 200 {object} response.Response{data=storesvc.StoreUninstallResult} "操作成功"
// @Router /store/installed/{id}/power [post]
func (h *Handler) InstalledPower(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	action := strings.TrimSpace(c.Query("action"))
	logs, err := h.svc.PowerStore(id, action)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "该应用缺少编排文件，无法执行电源操作")
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			response.ErrorResponse(c, 500, err.Error())
		}
		return
	}
	response.Success(c, "操作成功", storesvc.StoreUninstallResult{Logs: logs})
}

// InstalledUninstall 卸载应用。
//
// @Summary 卸载应用
// @Description 按 ID 卸载已安装应用：面板原生执行 docker compose down（停止并删除容器）。
// @Description 勾选 delete_volumes 时追加 -v 删除 compose 声明的数据卷，默认保留。
// @Description 勾选 delete_images 时 down 后删除 compose 声明的镜像（config 读取清单
// @Description 后逐个 docker rmi，仍被其他容器使用的自动保留），默认保留镜像。
// @Description 级联清理（默认关闭，依赖方向决定勾选顺序：网站 → 上游 → 后端节点）：
// @Description cleanup_sites 删除关联网站、cleanup_upstreams 删除关联上游
// @Description （仍绑未删网站的自动保留）、cleanup_nodes 删除关联后端节点
// @Description （仍被上游占用的自动保留）。execute=0 时返回动作预览与关联资源清单。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param execute query int false "1=真正执行卸载，0=仅返回动作预览与关联资源清单"
// @Param delete_volumes query int false "1=同时删除 compose 声明的数据卷，0=保留（默认）"
// @Param delete_images query int false "1=同时删除 compose 声明的镜像（仍被其他容器使用的自动保留），0=保留（默认）"
// @Param remove_dir query int false "1=卸载后删除应用安装目录（含数据，目录须在面板工作目录内，默认 0）"
// @Param cleanup_sites query int false "1=级联删除关联网站（默认 0）"
// @Param cleanup_upstreams query int false "1=级联删除关联上游（默认 0）"
// @Param cleanup_nodes query int false "1=级联删除关联后端节点（默认 0）"
// @Param cleanup_databases query int false "1=级联删除安装时创建的关联数据库与专属账号（默认 0；Redis 关联不建库无需删除）"
// @Success 200 {object} response.Response{data=storesvc.StoreUninstallResult} "操作成功"
// @Router /store/installed/{id}/uninstall [post]
func (h *Handler) InstalledUninstall(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	p := &storedata.UninstallParams{
		ID:               uint(id),
		Execute:          atoi(c, "execute") == 1,
		DeleteVolumes:    atoi(c, "delete_volumes") == 1,
		DeleteImages:     atoi(c, "delete_images") == 1,
		RemoveDir:        atoi(c, "remove_dir") == 1,
		CleanupSites:     atoi(c, "cleanup_sites") == 1,
		CleanupUpstreams: atoi(c, "cleanup_upstreams") == 1,
		CleanupNodes:     atoi(c, "cleanup_nodes") == 1,
		CleanupDatabases: atoi(c, "cleanup_databases") == 1,
	}
	res, err := h.svc.UninstallStore(p)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "该应用缺少编排文件，无法执行卸载；请手动清理容器，或删除安装记录")
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			response.ErrorResponse(c, 500, err.Error())
		}
		return
	}
	response.Success(c, "操作成功", res)
}

// InstalledEnv 读取已安装应用的变量文件（.env）。
//
// @Summary 读取已安装应用变量文件
// @Description 按 ID 读取已安装应用的 .env 变量文件；二进制应用同时返回
// @Description systemd 服务名与运行状态（编辑保存后自动重启生效）。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Response{data=storesvc.InstalledEnv} "操作成功"
// @Router /store/installed/{id}/env [get]
func (h *Handler) InstalledEnv(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	env, err := h.svc.ReadInstalledEnv(uint(id))
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "安装记录不存在")
			return
		}
		response.ServerError(c, "读取变量文件失败")
		return
	}
	response.Success(c, "操作成功", env)
}

// InstalledEnvSave 保存已安装应用的变量文件（.env）。
//
// @Summary 保存已安装应用变量文件
// @Description 校验并写入 .env；二进制应用服务运行中时自动重启使新变量生效。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param body body storesvc.InstalledEnvForm true "变量文件内容"
// @Success 200 {object} response.Response "操作成功"
// @Router /store/installed/{id}/env [put]
func (h *Handler) InstalledEnvSave(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	form := storesvc.InstalledEnvForm{}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.SaveInstalledEnv(uint(id), form.Content); err != nil {
		switch {
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, err.Error())
		default:
			response.ServerError(c, "保存变量文件失败")
		}
		return
	}
	response.Success(c, "操作成功", nil)
}
