// 已安装应用：列表 / 详情 / 卸载 / 删除记录。
package store

import (
	"errors"
	"strings"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
	"cnb.cool/liumou.site/GoPanel/internal/handler/params"
	"cnb.cool/liumou.site/GoPanel/internal/response"
	storesvc "cnb.cool/liumou.site/GoPanel/internal/service/store"
)

// Installed 已安装应用列表。
//
// @Summary 已安装应用列表
// @Description 返回已安装应用列表
// @Tags store
// @Produce json
// @Success 200 {object} response.Body{data=[]storedata.InstalledView} "操作成功"
// @Router /store/installed [get]
func (h *Handler) Installed(c *gin.Context) {
	req := &storedata.InstalledQueryRequest{
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
		Keyword: c.Query("keyword"),
	}
	req.Normalize()
	rows, total, err := h.svc.ListInstalled(req)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "查询已安装应用失败")
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: req.Page, Size: req.Size})
}

// InstalledDetail 已安装应用详情。
//
// @Summary 已安装应用详情
// @Description 按 ID 查询已安装应用详情（含端口、挂载与环境变量）
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Body{data=storesvc.StoreInstalledDetail} "操作成功"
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
	response.OK(c, detail)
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
// @Success 200 {object} response.Body{data=storesvc.StoreLogsResult} "操作成功"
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
			response.Error(c, 500, err.Error())
		}
		return
	}
	response.OK(c, storesvc.StoreLogsResult{Logs: logs})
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
// @Success 200 {object} response.Body{data=storesvc.StoreUninstallResult} "操作成功"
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
			response.Error(c, 500, err.Error())
		}
		return
	}
	response.OK(c, storesvc.StoreUninstallResult{Logs: logs})
}

// InstalledUninstall 卸载应用。
//
// @Summary 卸载应用
// @Description 按 ID 卸载已安装应用：面板原生执行 docker compose down（停止并删除容器）。
// @Description 勾选 delete_volumes 时追加 -v 删除 compose 声明的数据卷，默认保留。
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Param execute query int false "1=真正执行卸载，0=仅返回动作预览"
// @Param delete_volumes query int false "1=同时删除 compose 声明的数据卷，0=保留（默认）"
// @Param remove_dir query int false "1=卸载后删除应用安装目录（含数据，目录须在面板工作目录内，默认 0）"
// @Success 200 {object} response.Body{data=storesvc.StoreUninstallResult} "操作成功"
// @Router /store/installed/{id}/uninstall [post]
func (h *Handler) InstalledUninstall(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	execute := atoi(c, "execute") == 1
	deleteVolumes := atoi(c, "delete_volumes") == 1
	removeDir := atoi(c, "remove_dir") == 1
	logs, err := h.svc.UninstallStore(id, execute, deleteVolumes, removeDir)
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "该应用缺少编排文件，无法执行卸载；请手动清理容器，或删除安装记录")
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "安装记录不存在")
		default:
			response.Error(c, 500, err.Error())
		}
		return
	}
	response.OK(c, storesvc.StoreUninstallResult{Logs: logs})
}

// InstalledDelete 删除安装记录。
//
// @Summary 删除安装记录
// @Description 按 ID 删除安装记录（不执行卸载）
// @Tags store
// @Produce json
// @Param id path int true "安装ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /store/installed/{id} [delete]
func (h *Handler) InstalledDelete(c *gin.Context) {
	id, ok := params.ID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.RemoveInstalled(id); err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "安装记录不存在")
			return
		}
		response.ServerError(c, "删除安装记录失败")
		return
	}
	response.OK(c, nil)
}
