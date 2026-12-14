package aiassistant

import (
	"github.com/gin-gonic/gin"

	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liuyi178/library/response"
)

// PanelContext 面板只读概览（字段白名单，30 秒缓存）。
//
// @Summary AI 面板概览上下文
// @Description 返回站点/证书/容器/数据库等只读统计，绝不含凭据
// @Tags aiassistant
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/context/panel [get]
func (h *Handler) PanelContext(c *gin.Context) {
	view, err := h.svc.PanelContext()
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// FileContext 受控读取日志/配置文件尾部内容作为分析上下文。
//
// @Summary AI 文件上下文
// @Description 路径需在白名单内、禁止敏感文件，仅返回末尾若干行（64KB 上限）
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.FileContextRequest true "文件读取请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /ai/context/file [post]
func (h *Handler) FileContext(c *gin.Context) {
	req := &aiassistantdata.FileContextRequest{}
	if !bindJSON(c, req) {
		return
	}
	view, err := h.svc.ReadFileContext(req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}
