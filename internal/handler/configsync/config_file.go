// config_file.go 网站服务配置文件的在线编辑 HTTP 处理（列表 / 读取 / 保存 / 重载）。
// 与 configsync.go 分离仅为控制单文件行数（门禁上限 300 行）；
// 扫描 / 导入 / 导出见 configsync.go。
package configsync

import (
	"errors"
	"strings"

	configsyncdata "cnb.cool/liumou178/GoPanel/internal/model/configsync"
	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/webserver"
	"cnb.cool/liuyi178/library/response"
)

// ConfigFileList 列出可在线编辑的配置文件。
//
// @Summary 配置文件列表
// @Description 列出指定服务（nginx / openresty / caddy）生效配置目录下的配置文件（主配置置顶）；kind=all 时聚合全部**已安装**服务目标（含容器形态，容器目标给挂载映射的宿主机站点目录），条目携带各自 target 标识
// @Tags config_sync
// @Produce json
// @Param kind query string true "服务类型：all / nginx / openresty / caddy"
// @Success 200 {object} response.Response "操作成功"
// @Router /config-sync/files [get]
func (h *Handler) ConfigFileList(c *gin.Context) {
	if strings.EqualFold(strings.TrimSpace(c.Query(`kind`)), `all`) {
		response.Success(c, "操作成功", h.fileListAll())
		return
	}
	list, err := h.svc.ConfigFileList(kind(c))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", list)
}

// fileListAll 聚合全部已安装服务目标（原生 + 容器形态）的站点配置文件。
// 目标发现走 webserver.Targets()（容器感知：容器目标给出挂载映射出的
// 宿主机站点目录），逐目标用 configsync 的目录白名单列举并合并去重。
func (h *Handler) fileListAll() *configsyncdata.ConfigFileListResult {
	result := &configsyncdata.ConfigFileListResult{Kind: `all`, List: []*configsyncdata.ConfigFileInfo{}}
	seen := map[string]bool{}
	for _, t := range webserver.Targets() {
		if !t.Installed || strings.Compare(t.ConfDir, ``) == 0 {
			continue
		}
		label := t.DisplayName
		if t.RunMode == servicemgrdata.ModeDocker {
			label += `（容器 ` + t.Container + `）`
		}
		sub := h.svc.ConfigFileListForTarget(t.Key, t.Kind, label, []string{t.ConfDir})
		for _, item := range sub.List {
			if seen[item.Path] {
				continue
			}
			seen[item.Path] = true
			result.List = append(result.List, item)
			result.Exists = true
		}
	}
	return result
}

// targetDirs 解析目标键的目录白名单（站点目录）；目标不存在返回 nil。
func targetDirs(targetKey string) (kind string, dirs []string) {
	t := webserver.ResolveTarget(strings.TrimSpace(targetKey))
	if t == nil || strings.Compare(t.ConfDir, ``) == 0 {
		return ``, nil
	}
	return t.Kind, []string{t.ConfDir}
}

// ConfigFileRead 读取配置文件内容。
//
// @Summary 读取配置文件
// @Description 按路径读取配置文件内容（必须位于该服务的生效配置目录内）
// @Tags config_sync
// @Produce json
// @Param kind query string true "服务类型"
// @Param path query string true "配置文件绝对路径"
// @Param target query string false "落盘目标键（kind@run_mode[:container]，聚合视图的文件按其目标校验目录白名单）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "路径不合法"
// @Router /config-sync/file [get]
func (h *Handler) ConfigFileRead(c *gin.Context) {
	targetKind, dirs := targetDirs(c.Query(`target`))
	if strings.Compare(targetKind, ``) != 0 {
		content, err := h.svc.ConfigFileReadForTarget(targetKind, c.Query("path"), dirs)
		switch {
		case err == nil:
			response.Success(c, "操作成功", content)
		case errors.Is(err, configsync.ErrInvalidPath):
			response.BadRequest(c, err.Error())
		default:
			response.ServerError(c, "读取配置文件失败: "+err.Error())
		}
		return
	}
	content, err := h.svc.ConfigFileRead(kind(c), c.Query("path"))
	switch {
	case err == nil:
		response.Success(c, "操作成功", content)
	case errors.Is(err, configsync.ErrUnsupportedKind), errors.Is(err, configsync.ErrInvalidPath):
		response.BadRequest(c, err.Error())
	default:
		response.ServerError(c, "读取配置文件失败: "+err.Error())
	}
}

// ConfigFileSave 保存配置文件（自动备份 + 语法校验）。
//
// @Summary 保存配置文件
// @Description 保存前自动备份原文件并执行语法校验（nginx -t / caddy validate）；校验未通过时拒绝保存，可用 force 跳过
// @Tags config_sync
// @Accept json
// @Produce json
// @Param body body configsyncdata.ConfigFileSaveRequest true "保存请求（target 非空时按目标目录白名单校验路径）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "语法校验未通过或路径不合法"
// @Router /config-sync/file [post]
func (h *Handler) ConfigFileSave(c *gin.Context) {
	var req configsyncdata.ConfigFileSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if strings.Compare(strings.TrimSpace(req.Target), ``) != 0 {
		targetKind, dirs := targetDirs(req.Target)
		if strings.Compare(targetKind, ``) == 0 {
			response.BadRequest(c, "落盘目标不存在或已卸载")
			return
		}
		req.Kind = targetKind
		result, err := h.svc.ConfigFileSaveForTarget(configsyncdata.ConfigFileSaveParams{
			Kind:    targetKind,
			Dirs:    dirs,
			Path:    req.Path,
			Content: req.Content,
			Force:   req.Force,
		})
		h.respondFileSave(c, result, err)
		return
	}
	result, err := h.svc.ConfigFileSave(req.Kind, req.Path, req.Content, req.Force)
	switch {
	case errors.Is(err, configsync.ErrUnsupportedKind), errors.Is(err, configsync.ErrInvalidPath):
		response.BadRequest(c, err.Error())
		return
	case err != nil:
		response.ServerError(c, "保存配置文件失败: "+err.Error())
		return
	}
	h.respondFileSave(c, result, nil)
}

// respondFileSave 保存结果响应（校验未通过按 400 返回，附校验输出）
func (h *Handler) respondFileSave(c *gin.Context, result *configsyncdata.ConfigFileSaveResult, err error) {
	switch {
	case err != nil && (errors.Is(err, configsync.ErrUnsupportedKind) || errors.Is(err, configsync.ErrInvalidPath)):
		response.BadRequest(c, err.Error())
		return
	case err != nil:
		response.ServerError(c, "保存配置文件失败: "+err.Error())
		return
	}
	if result == nil {
		response.ServerError(c, "保存配置文件失败: 结果为空")
		return
	}
	if result.Validated && !result.ValidatePassed {
		response.ErrorResponse(c, 400, "语法校验未通过，文件未保存：\n"+result.ValidateOutput)
		return
	}
	response.Success(c, "操作成功", result)
}

// ConfigFileReload 重载网站服务。
//
// @Summary 重载网站服务
// @Description 对指定服务执行 systemd reload（失败自动回退 restart）
// @Tags config_sync
// @Accept json
// @Produce json
// @Param body body configsyncdata.ConfigFileReloadRequest true "重载请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /config-sync/reload [post]
func (h *Handler) ConfigFileReload(c *gin.Context) {
	var req configsyncdata.ConfigFileReloadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ConfigFileReload(req.Kind); err != nil {
		response.BadRequest(c, "重载失败: "+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// Scan 扫描本地配置文件。
//
// @Summary 扫描配置文件
// @Description 扫描本地配置文件，返回可同步的配置项列表
// @Tags config_sync
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /config-sync/scan [get]
