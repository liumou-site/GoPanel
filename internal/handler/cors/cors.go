// Package cors 跨域(CORS)设置域 gin 路由处理。
//
// 迁移自 backend/handler/cors.go：REST 风格，
// 语义与旧接口一一对应（查询/保存/重置，KV 覆盖 + 启动配置兜底）。
package cors

import (
	"strings"

	corsdata "cnb.cool/liumou178/GoPanel/internal/model/cors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/sysconfig"
	"cnb.cool/liuyi178/library/response"
)

// Handler 跨域设置路由处理器。
type Handler struct{}

// New 创建跨域设置处理器。
func New() *Handler {
	return &Handler{}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(``, h.Index)
	g.POST(``, h.Save)
	g.POST(`reset`, h.Reset)
}

// Index 查询跨域设置。
//
// @Summary CORS 配置查询
// @Description 查询跨域（CORS）配置
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /cors [get]
func (h *Handler) Index(c *gin.Context) {
	response.Success(c, "操作成功", corsdata.StateResponse{
		Effective: sysconfig.EffectiveCORS(),
		Defaults:  sysconfig.CORSDefaults(),
		Source:    sysconfig.CORSSource(),
	})
}

// Save 保存跨域设置（立即生效，无需重启）。
//
// @Summary 保存 CORS 配置
// @Description 保存跨域（CORS）配置
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /cors [post]
func (h *Handler) Save(c *gin.Context) {
	form := &corsdata.SaveRequest{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, err.Error())
		return
	}
	cfg := corsdata.Config{
		Enabled:          form.Enabled,
		AllowOrigins:     cleanOrigins(form.AllowOrigins),
		AllowCredentials: form.AllowCredentials,
		MaxAge:           form.MaxAge,
	}
	if err := sysconfig.SaveCORS(cfg); err != nil {
		httperr.Failure(c, "保存跨域设置失败", err)
		return
	}
	response.Success(c, "操作成功", corsdata.StateResponse{
		Effective: sysconfig.EffectiveCORS(),
		Defaults:  sysconfig.CORSDefaults(),
		Source:    sysconfig.CORSSource(),
	})
}

// Reset 重置跨域设置（删除后台覆盖，回退启动配置）。
//
// @Summary 重置 CORS 配置
// @Description 重置跨域（CORS）配置为默认值
// @Tags safe_entry
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /cors/reset [post]
func (h *Handler) Reset(c *gin.Context) {
	if err := sysconfig.ResetCORS(); err != nil {
		httperr.Failure(c, "重置跨域设置失败", err)
		return
	}
	response.Success(c, "操作成功", corsdata.StateResponse{
		Effective: sysconfig.EffectiveCORS(),
		Defaults:  sysconfig.CORSDefaults(),
		Source:    sysconfig.CORSSource(),
	})
}

// cleanOrigins 清洗允许来源：去空白、去空项。
func cleanOrigins(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); strings.Compare(trimmed, ``) != 0 {
			out = append(out, trimmed)
		}
	}
	return out
}
