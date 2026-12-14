// tools.go AI 数据工具权限开关的路由处理。
package aiassistant

import (
	"github.com/gin-gonic/gin"

	aiassistantdata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liuyi178/library/response"
)

// ToolSettings 查看数据工具权限开关与 MCP 接入地址。
//
// @Summary AI 数据工具权限视图
// @Description 返回 db_query / api_request 两个权限开关的当前状态与 MCP 接入地址
// @Tags aiassistant
// @Produce json
// @Success 200 {object} response.Response{data=aiassistantdata.ToolSettingsView} "工具权限视图"
// @Router /ai/tools/settings [get]
func (h *Handler) ToolSettings(c *gin.Context) {
	view := h.svc.ToolSettingsView()
	view.MCPEndpoint = mcpEndpoint(c)
	response.Success(c, "操作成功", view)
}

// ToolSettingsSave 更新数据工具权限开关（nil 字段保持原值）。
//
// @Summary 更新 AI 数据工具权限
// @Description db_query=允许 AI 只读查询面板数据库；api_request=允许 AI GET 调用面板接口
// @Tags aiassistant
// @Produce json
// @Param body body aiassistantdata.SaveToolSettingsRequest true "权限开关"
// @Success 200 {object} response.Response{data=aiassistantdata.ToolSettingsView} "更新后的权限视图"
// @Router /ai/tools/settings [put]
func (h *Handler) ToolSettingsSave(c *gin.Context) {
	req := &aiassistantdata.SaveToolSettingsRequest{}
	if !bindJSON(c, req) {
		return
	}
	view, err := h.svc.SaveToolSettings(req)
	if err != nil {
		writeError(c, err)
		return
	}
	view.MCPEndpoint = mcpEndpoint(c)
	response.Success(c, "操作成功", view)
}

// mcpEndpoint 按当前请求推导 MCP 接入地址（外部 AI 工具配置用）。
func mcpEndpoint(c *gin.Context) string {
	scheme := `http`
	if c.Request != nil && c.Request.TLS != nil {
		scheme = `https`
	}
	host := c.Request.Host
	return scheme + `://` + host + `/api/mcp`
}
