// Package configsync 本地配置同步域 gin 路由处理。
//
// 迁移自 backend/handler/config_sync.go：REST 风格，
// 语义与旧接口一一对应（扫描/导入本地到库/导出库到本地 Caddyfile）。
package configsync

import (
	"errors"

	configpathdata "cnb.cool/liumou.site/GoPanel/internal/model/configpath"
	configsyncdata "cnb.cool/liumou.site/GoPanel/internal/model/configsync"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	"cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/configpath"
	"cnb.cool/liumou.site/GoPanel/internal/service/sysconfig/configsync"
)

// Handler 配置同步路由处理器。
type Handler struct {
	svc *configsync.ConfigSyncService // 配置同步业务服务（扫描/导入/导出）
}

// New 创建配置同步处理器。
func New(svc *configsync.ConfigSyncService) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`scan`, h.Scan)
	g.POST(`import_local`, h.ImportLocal)
	g.POST(`export_local`, h.ExportLocal)
	g.GET(`files`, h.ConfigFileList)
	g.GET(`file`, h.ConfigFileRead)
	g.POST(`file`, h.ConfigFileSave)
	g.POST(`reload`, h.ConfigFileReload)
}

// kind 读取请求中的服务类型参数（nginx/caddy；为空或 all 表示全部）。
func kind(c *gin.Context) string {
	k := c.Query("kind")
	if k == `` {
		k = c.Query("type")
	}
	return k
}

// ConfigFileList 列出可在线编辑的配置文件。
//
// @Summary 配置文件列表
// @Description 列出指定服务（nginx / openresty / caddy）生效配置目录下的配置文件，主配置置顶
// @Tags config_sync
// @Produce json
// @Param kind query string true "服务类型：nginx / openresty / caddy"
// @Success 200 {object} response.Body "操作成功"
// @Router /config-sync/files [get]
func (h *Handler) ConfigFileList(c *gin.Context) {
	list, err := h.svc.ConfigFileList(kind(c))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, list)
}

// ConfigFileRead 读取配置文件内容。
//
// @Summary 读取配置文件
// @Description 按路径读取配置文件内容（必须位于该服务的生效配置目录内）
// @Tags config_sync
// @Produce json
// @Param kind query string true "服务类型"
// @Param path query string true "配置文件绝对路径"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "路径不合法"
// @Router /config-sync/file [get]
func (h *Handler) ConfigFileRead(c *gin.Context) {
	content, err := h.svc.ConfigFileRead(kind(c), c.Query("path"))
	switch {
	case err == nil:
		response.OK(c, content)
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
// @Param body body configsyncdata.ConfigFileSaveRequest true "保存请求"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "语法校验未通过或路径不合法"
// @Router /config-sync/file [post]
func (h *Handler) ConfigFileSave(c *gin.Context) {
	var req configsyncdata.ConfigFileSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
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
	// 校验未通过：按 400 返回，附校验输出供前端展示（结果体仍含备份路径等信息）
	if result.Validated && !result.ValidatePassed {
		response.Error(c, 400, "语法校验未通过，文件未保存：\n"+result.ValidateOutput)
		return
	}
	response.OK(c, result)
}

// ConfigFileReload 重载网站服务。
//
// @Summary 重载网站服务
// @Description 对指定服务执行 systemd reload（失败自动回退 restart）
// @Tags config_sync
// @Accept json
// @Produce json
// @Param body body configsyncdata.ConfigFileReloadRequest true "重载请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /config-sync/reload [post]
func (h *Handler) ConfigFileReload(c *gin.Context) {
	var req configsyncdata.ConfigFileReloadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ConfigFileReload(req.Kind); err != nil {
		response.BadRequest(c, "重载失败: "+err.Error())
		return
	}
	response.OK(c, nil)
}

// Scan 扫描本地配置文件。
//
// @Summary 扫描配置文件
// @Description 扫描本地配置文件，返回可同步的配置项列表
// @Tags config_sync
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /config-sync/scan [get]
func (h *Handler) Scan(c *gin.Context) {
	k := kind(c)
	files, err := h.svc.ScanLocalByKind(k)
	if err != nil {
		c.Error(err)
		response.ServerError(c, "扫描本地配置目录失败")
		return
	}
	paths := configpath.EffectivePaths()
	response.OK(c, configsyncdata.ScanResult{
		Dir:      configpath.LocalConfigDir(),
		Kind:     k,
		Targets:  configsync.SyncTargets(),
		Paths:    paths,
		Files:    files,
		ScanDirs: scanDirs(k, paths),
	})
}

// scanDirs 返回本次扫描涉及的配置目录。
func scanDirs(k string, paths configpathdata.Paths) map[string]string {
	result := map[string]string{
		configpath.ServerKindNginx:     paths.Nginx.ConfigDir,
		configpath.ServerKindOpenResty: paths.OpenResty.ConfigDir,
		configpath.ServerKindCaddy:     paths.Caddy.ConfigDir,
	}
	switch k {
	case configpath.ServerKindNginx:
		delete(result, configpath.ServerKindOpenResty)
		delete(result, configpath.ServerKindCaddy)
	case configpath.ServerKindOpenResty:
		delete(result, configpath.ServerKindNginx)
		delete(result, configpath.ServerKindCaddy)
	case configpath.ServerKindCaddy:
		delete(result, configpath.ServerKindNginx)
		delete(result, configpath.ServerKindOpenResty)
	}
	return result
}

// ImportLocal 本地配置同步到数据库（仅新增不存在的站点）。
//
// @Summary 导入本地配置
// @Description 从本地文件导入配置
// @Tags config_sync
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /config-sync/import_local [post]
func (h *Handler) ImportLocal(c *gin.Context) {
	result, err := h.svc.ImportFromLocalByKind(kind(c))
	if err != nil {
		c.Error(err)
		response.ServerError(c, "本地配置导入失败")
		return
	}
	response.OK(c, result)
}

// ExportLocal 数据库配置同步到本地（增量导出 Caddyfile，不覆盖已有文件）。
//
// @Summary 导出本地配置
// @Description 把当前配置导出到本地文件
// @Tags config_sync
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /config-sync/export_local [post]
func (h *Handler) ExportLocal(c *gin.Context) {
	result, err := h.svc.ExportToLocal()
	if err != nil {
		c.Error(err)
		response.ServerError(c, "配置导出到本地失败")
		return
	}
	response.OK(c, result)
}
