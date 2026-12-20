// Package configpath 服务路径配置域 gin 路由处理。
//
// 迁移自 backend/handler/config_path.go：REST 风格，
// 语义与旧接口一一对应（查询/保存/重置/自动探测）。
package configpath

import (
	"strings"

	configpathdata "cnb.cool/liumou178/GoPanel/internal/model/configpath"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configpath"
	"cnb.cool/liuyi178/library/response"
)

// Handler 服务路径配置路由处理器。
type Handler struct{}

// New 创建路径配置处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(``, h.Save)
	g.POST(`reset`, h.Reset)
	g.GET(`detect`, h.Detect)
}

// Index 查询服务路径配置（生效/来源/自动探测候选）。
//
// @Summary 配置目录查询
// @Description 返回当前生效的 nginx/caddy 配置目录与站点目录
// @Tags config_path
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /config-path [get]
func (h *Handler) Index(c *gin.Context) {
	response.Success(c, "操作成功", configpath.EffectivePaths())
}

// Save 保存服务路径配置（字段留空表示取消该项自定义）。
//
// @Summary 保存配置目录
// @Description 保存自定义的 nginx/caddy 配置目录与站点目录
// @Tags config_path
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /config-path [post]
func (h *Handler) Save(c *gin.Context) {
	req := configpathdata.SaveRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	paths := configpath.ConfigPathRequestPaths(req)
	for key, value := range paths {
		trimmed := strings.TrimSpace(value)
		if strings.Compare(trimmed, ``) == 0 {
			continue
		}
		if err := configpath.EnsureDir(trimmed); err != nil {
			response.BadRequest(c, "目录不可用（"+key+"）："+trimmed)
			return
		}
	}
	if err := configpath.SaveConfigPaths(paths, req.AutoDetect); err != nil {
		httperr.Failure(c, "保存路径配置失败", err)
		return
	}
	response.Success(c, "操作成功", configpath.EffectivePaths())
}

// Reset 重置服务路径配置（清空自定义，恢复自动探测>内置默认值）。
//
// @Summary 重置配置目录
// @Description 重置配置目录为自动探测到的默认值
// @Tags config_path
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /config-path/reset [post]
func (h *Handler) Reset(c *gin.Context) {
	if err := configpath.ResetConfigPaths(); err != nil {
		httperr.Failure(c, "重置路径配置失败", err)
		return
	}
	response.Success(c, "操作成功", configpath.EffectivePaths())
}

// Detect 立即执行一次自动探测。
//
// @Summary 自动探测配置目录
// @Description 自动探测系统上 nginx/caddy 的默认配置目录与站点目录
// @Tags config_path
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /config-path/detect [get]
func (h *Handler) Detect(c *gin.Context) {
	response.Success(c, "操作成功", configpathdata.DetectResult{
		Detected: configpath.DetectAll(),
		Paths:    configpath.EffectivePaths(),
	})
}
