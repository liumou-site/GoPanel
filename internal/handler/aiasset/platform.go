package aiasset

import (
	"github.com/gin-gonic/gin"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liuyi178/library/response"
)

// PlatformList 平台列表。
//
// @Summary AI 平台列表
// @Description 返回内置与自定义平台（含账户数、模型清单与同步时间）
// @Tags aiasset
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/platforms [get]
func (h *Handler) PlatformList(c *gin.Context) {
	views, err := h.svc.ListPlatforms()
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", views)
}

// PlatformSave 新增或编辑平台。
//
// @Summary 保存 AI 平台
// @Description Uuid 为空表示新增；内置平台允许编辑但不可修改标识
// @Tags aiasset
// @Accept json
// @Produce json
// @Param body body aiassetdata.SavePlatformRequest true "平台信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/platforms [post]
func (h *Handler) PlatformSave(c *gin.Context) {
	req := &aiassetdata.SavePlatformRequest{}
	if !bindJSON(c, req) {
		return
	}
	view, err := h.svc.SavePlatform(req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// PlatformDelete 删除平台。
//
// @Summary 删除 AI 平台
// @Description 平台下仍有账户时拒绝删除
// @Tags aiasset
// @Produce json
// @Param uuid path string true "平台 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/platforms/{uuid} [delete]
func (h *Handler) PlatformDelete(c *gin.Context) {
	if err := h.svc.DeletePlatform(c.Param(`uuid`)); err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// PlatformProbeModels 实时拉取官方模型清单（只读，不落库）。
//
// @Summary 获取平台可用模型
// @Description 用平台配置与调用方现场提供的 API Key（或指定账户已保存的密钥）实时请求平台官方 /models 接口，返回候选模型清单；不修改平台记录、不要求账户已验证
// @Tags aiasset
// @Accept json
// @Produce json
// @Param uuid path string true "平台 UUID"
// @Param body body aiassetdata.ProbeModelsRequest false "密钥或账户 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/platforms/{uuid}/models [post]
func (h *Handler) PlatformProbeModels(c *gin.Context) {
	req := &aiassetdata.ProbeModelsRequest{}
	if !bindJSON(c, req) {
		return
	}
	models, err := h.svc.ProbeModels(c.Param(`uuid`), req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", models)
}

// SyncModelsRequest 同步模型清单时需要一个已配置密钥的账户。
type SyncModelsRequest struct {
	AccountUuid string `json:"account_uuid"`
}

// PlatformSyncModels 用账户密钥实时拉取平台模型清单。
//
// @Summary 同步平台模型清单
// @Description 使用指定账户的密钥调用平台 /models 接口并回写平台模型清单
// @Tags aiasset
// @Accept json
// @Produce json
// @Param uuid path string true "平台 UUID"
// @Param body body SyncModelsRequest true "账户 UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /aiasset/platforms/{uuid}/sync-models [post]
func (h *Handler) PlatformSyncModels(c *gin.Context) {
	req := &SyncModelsRequest{}
	if !bindJSON(c, req) {
		return
	}
	models, err := h.svc.SyncModels(c.Param(`uuid`), req.AccountUuid)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", models)
}
