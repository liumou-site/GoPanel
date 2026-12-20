// apikeys.go API Key 管理路由（独立 /manager/apikey 资源）。
//
// API Key 用于外部程序以 X-API-Key 头调用面板已登录接口；
// 每个 Key 必须绑定 IP 白名单（IP 或 CIDR 列表，禁止「任意地址」），
// 总开关在 API Key 管理页控制，关闭后全部 Key 失效。
package settings

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/middleware"
	apikeysvc "cnb.cool/liumou178/GoPanel/internal/service/apikey"
	"cnb.cool/liuyi178/library/response"
)

// RegisterAPIKey 注册 API Key 路由（独立 manager/apikey 资源，便于按角色单独授权）。
func (h *Handler) RegisterAPIKey(g *gin.RouterGroup) {
	g.GET(``, h.ApiKeyState)
	g.POST(`/enabled`, h.ApiKeyToggle)
	g.POST(``, h.ApiKeyCreate)
	g.PUT(`/:id`, h.ApiKeyUpdate)
	g.POST(`/:id/rotate`, h.ApiKeyRotate)
	g.DELETE(`/:id`, h.ApiKeyDelete)
}

// apiKeyUpsertForm 创建 / 更新 API Key 的请求体。
type apiKeyUpsertForm struct {
	Name        string                 `json:"name"`        // 展示名
	Remark      string                 `json:"remark"`      // 备注
	Whitelist   []string               `json:"whitelist"`   // IP 白名单（IP 或 CIDR 列表，必填）
	Permissions []apikeysvc.Permission `json:"permissions"` // 业务资源/动作，创建时至少一项
	Enabled     *bool                  `json:"enabled"`     // 是否启用（更新时可改；创建恒为 true）
	ExpiresAt   *int64                 `json:"expires_at"`  // 过期时间（Unix 秒，nil 不修改，0 永不过期）
}

// ApiKeyState 查询 API Key 功能状态：总开关、Key 列表与当前客户端 IP
// （当前 IP 供新建 Key 时作为白名单默认值）。
//
// @Summary API Key 功能状态
// @Description 返回总开关、全部 Key（仅返回脱敏密钥，不返回明文）、业务权限目录与当前请求来源 IP
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey [get]
func (h *Handler) ApiKeyState(c *gin.Context) {
	response.Success(c, "操作成功", apikeysvc.StateResponse{
		Enabled:  apikeysvc.Enabled(),
		Keys:     apikeysvc.List(),
		Catalog:  apikeysvc.Catalog(),
		ClientIP: c.ClientIP(),
	})
}

// ApiKeyToggle 开启 / 关闭 API Key 功能。
//
// @Summary 设置 API Key 功能开关
// @Description 关闭后全部 Key 立即失效（不影响会话 / Bearer 登录）
// @Tags settings
// @Produce json
// @Param body body object{enabled=bool} true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey/enabled [post]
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
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", apikeysvc.EnabledResponse{Enabled: form.Enabled})
}

// ApiKeyCreate 新建 API Key（白名单必填，禁止为空与「任意地址」）。
//
// @Summary 新建 API Key
// @Description 生成 gpk_ 前缀密钥并绑定必填的 IP 白名单；至少选择一项业务权限，管理类资源不可授予
// @Tags settings
// @Produce json
// @Param body body apiKeyUpsertForm true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey [post]
func (h *Handler) ApiKeyCreate(c *gin.Context) {
	form := &apiKeyUpsertForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	var expiresAt int64
	if form.ExpiresAt != nil {
		expiresAt = *form.ExpiresAt
	}
	key, err := apikeysvc.Create(apikeysvc.CreateInput{
		Name: form.Name, Remark: form.Remark, Whitelist: form.Whitelist,
		Permissions: form.Permissions, CreatedBy: c.GetString(middleware.CtxUserID),
		ExpiresAt: expiresAt,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", key)
}

// ApiKeyUpdate 修改 API Key（密钥不变）。
//
// @Summary 修改 API Key
// @Description 可改名称 / 备注 / 白名单 / 业务权限 / 启用状态；白名单或权限传 null 表示不修改
// @Tags settings
// @Produce json
// @Param id path string true "Key ID"
// @Param body body apiKeyUpsertForm true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey/{id} [put]
func (h *Handler) ApiKeyUpdate(c *gin.Context) {
	id := c.Param(`id`)
	form := &apiKeyUpsertForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	key, err := apikeysvc.Update(id, apikeysvc.UpdateInput{
		Name: form.Name, Remark: form.Remark, Whitelist: form.Whitelist,
		Permissions: form.Permissions, Enabled: form.Enabled, ExpiresAt: form.ExpiresAt,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", key)
}

// ApiKeyDelete 删除 API Key。
//
// @Summary 删除 API Key
// @Description 删除后使用该 Key 的调用立即失效
// @Tags settings
// @Produce json
// @Param id path string true "Key ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey/{id} [delete]
func (h *Handler) ApiKeyDelete(c *gin.Context) {
	if err := apikeysvc.Delete(c.Param(`id`)); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// ApiKeyRotate 轮换 API Key 密钥。
//
// @Summary 轮换 API Key
// @Description 生成新的 gpk_ 密钥并立即失效旧密钥；新密钥仅在本次响应返回一次
// @Tags settings
// @Produce json
// @Param id path string true "Key ID"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/apikey/{id}/rotate [post]
func (h *Handler) ApiKeyRotate(c *gin.Context) {
	key, err := apikeysvc.Rotate(c.Param(`id`))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", key)
}
