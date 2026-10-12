// Package configsync 本地配置同步域 gin 路由处理。
//
// 迁移自 backend/handler/config_sync.go：REST 风格，
// 语义与旧接口一一对应（扫描/导入本地到库/导出库到本地 Caddyfile）。
package configsync

import (
	configpathdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/configpath"
	configsyncdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/configsync"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysconfig/configpath"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/sysconfig/configsync"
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

func (h *Handler) Scan(c *gin.Context) {
	k := kind(c)
	files, err := h.svc.ScanLocalByKind(k)
	if err != nil {
		_ = c.Error(err)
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
		_ = c.Error(err)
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
		_ = c.Error(err)
		response.ServerError(c, "配置导出到本地失败")
		return
	}
	response.OK(c, result)
}
