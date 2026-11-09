package aiassistant

import (
	"github.com/gin-gonic/gin"

	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/response"
)

// ConfigList 查询 AI 服务配置列表（脱敏）与服务商元信息。
//
// @Summary AI 服务配置列表
// @Description 返回已保存的服务商配置（API Key 仅脱敏预览）与可选服务商
// @Tags aiassistant
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /ai/config [get]
func (h *Handler) ConfigList(c *gin.Context) {
	response.OK(c, h.svc.List())
}

// ConfigSave 新增一组 AI 服务配置。
//
// @Summary 新增 AI 服务配置
// @Description API Key 加密落库；官方服务商会校验所选模型命中官方清单
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.SaveConfigRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /ai/config [post]
func (h *Handler) ConfigSave(c *gin.Context) {
	req := &aiassistantdata.SaveConfigRequest{}
	if !bindJSON(c, req) {
		return
	}
	req.ID = ``
	view, err := h.svc.Save(req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, view)
}

// ConfigUpdate 编辑一组 AI 服务配置（API Key 留空沿用）。
//
// @Summary 编辑 AI 服务配置
// @Description 按 ID 更新配置；API Key 留空表示沿用已保存的密钥
// @Tags aiassistant
// @Produce json
// @Param id path string true "配置ID"
// @Param body body aiassistantdata.SaveConfigRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /ai/config/{id} [put]
func (h *Handler) ConfigUpdate(c *gin.Context) {
	req := &aiassistantdata.SaveConfigRequest{}
	if !bindJSON(c, req) {
		return
	}
	req.ID = c.Param(`id`)
	view, err := h.svc.Save(req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, view)
}

// ConfigDelete 删除一组 AI 服务配置。
//
// @Summary 删除 AI 服务配置
// @Description 按 ID 删除；删除启用项时自动切换到第一组配置
// @Tags aiassistant
// @Produce json
// @Param id path string true "配置ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /ai/config/{id} [delete]
func (h *Handler) ConfigDelete(c *gin.Context) {
	if err := h.svc.Delete(c.Param(`id`)); err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, nil)
}

// ConfigActivate 切换当前启用的 AI 服务配置。
//
// @Summary 启用 AI 服务配置
// @Description 把指定配置设为对话默认使用的服务
// @Tags aiassistant
// @Produce json
// @Param id path string true "配置ID"
// @Success 200 {object} response.Body "操作成功"
// @Router /ai/config/{id}/activate [put]
func (h *Handler) ConfigActivate(c *gin.Context) {
	if err := h.svc.Activate(c.Param(`id`)); err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, h.svc.List())
}
