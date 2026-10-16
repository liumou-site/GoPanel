// apikeys.go 系统设置 - API Key 管理路由。
//
// API Key 用于外部程序以 X-API-Key 头调用面板已登录接口；
// 每个 Key 必须绑定 IP 白名单（IP 或 CIDR 列表，禁止「任意地址」），
// 总开关在系统设置中控制，关闭后全部 Key 失效。
package settings

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/middleware"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	apikeysvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/apikey"
)

// registerApiKey 注册 API Key 路由（挂在 /manager/settings/apikey 下）。
func (h *Handler) registerApiKey(g *gin.RouterGroup) {
	g.GET(`/apikey`, h.ApiKeyState)
	g.POST(`/apikey/enabled`, h.ApiKeyToggle)
	g.POST(`/apikey`, h.ApiKeyCreate)
	g.PUT(`/apikey/:id`, h.ApiKeyUpdate)
	g.DELETE(`/apikey/:id`, h.ApiKeyDelete)
}

// apiKeyUpsertForm 创建 / 更新 API Key 的请求体。
type apiKeyUpsertForm struct {
	Name      string   `json:"name"`      // 展示名
	Remark    string   `json:"remark"`    // 备注
	Whitelist []string `json:"whitelist"` // IP 白名单（IP 或 CIDR 列表，必填）
	Enabled   *bool    `json:"enabled"`   // 是否启用（更新时可改；创建恒为 true）
}

// ApiKeyState 查询 API Key 功能状态：总开关、Key 列表与当前客户端 IP
// （当前 IP 供新建 Key 时作为白名单默认值）。
//
// @Summary API Key 功能状态
// @Description 返回总开关、全部 Key（含密钥明文，仅系统设置页使用）与当前请求来源 IP
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/apikey [get]
func (h *Handler) ApiKeyState(c *gin.Context) {
	response.OK(c, gin.H{
		"enabled":   apikeysvc.Enabled(),
		"keys":      apikeysvc.List(),
		"client_ip": c.ClientIP(),
	})
}

// ApiKeyToggle 开启 / 关闭 API Key 功能。
//
// @Summary 设置 API Key 功能开关
// @Description 关闭后全部 Key 立即失效（不影响会话 / Bearer 登录）
// @Tags settings
// @Produce json
// @Param body body object{enabled=bool} true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/apikey/enabled [post]
func (h *Handler) ApiKeyToggle(c *gin.Context) {
	var form struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if err := apikeysvc.SetEnabled(form.Enabled); err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.OK(c, gin.H{"enabled": form.Enabled})
}

// ApiKeyCreate 新建 API Key（白名单必填，禁止为空与「任意地址」）。
//
// @Summary 新建 API Key
// @Description 生成 gpk_ 前缀密钥并绑定必填的 IP 白名单
// @Tags settings
// @Produce json
// @Param body body apiKeyUpsertForm true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/apikey [post]
func (h *Handler) ApiKeyCreate(c *gin.Context) {
	form := &apiKeyUpsertForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	key, err := apikeysvc.Create(form.Name, form.Remark, form.Whitelist, c.GetString(middleware.CtxUserID))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, key)
}

// ApiKeyUpdate 修改 API Key（密钥不变）。
//
// @Summary 修改 API Key
// @Description 可改名称 / 备注 / 白名单 / 启用状态；白名单传 null 表示不修改
// @Tags settings
// @Produce json
// @Param id path string true "Key ID"
// @Param body body apiKeyUpsertForm true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/apikey/{id} [put]
func (h *Handler) ApiKeyUpdate(c *gin.Context) {
	id := c.Param(`id`)
	form := &apiKeyUpsertForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	key, err := apikeysvc.Update(id, apikeysvc.UpdateInput{
		Name:      form.Name,
		Remark:    form.Remark,
		Whitelist: form.Whitelist,
		Enabled:   form.Enabled,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, key)
}

// ApiKeyDelete 删除 API Key。
//
// @Summary 删除 API Key
// @Description 删除后使用该 Key 的调用立即失效
// @Tags settings
// @Produce json
// @Param id path string true "Key ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/apikey/{id} [delete]
func (h *Handler) ApiKeyDelete(c *gin.Context) {
	if err := apikeysvc.Delete(c.Param(`id`)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, nil)
}
