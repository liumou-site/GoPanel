// terminal_command_handlers.go 数据库终端快捷命令 CRUD 的 HTTP 入口。
package database

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liuyi178/library/response"
)

// registerQuickCommandRoutes 挂载快捷命令端点。
func (h *Handler) registerQuickCommandRoutes(g *gin.RouterGroup) {
	g.GET(`terminal/commands`, h.QuickCommands)
	g.POST(`terminal/commands`, h.QuickCommandCreate)
	g.PUT(`terminal/commands/:uuid`, h.QuickCommandUpdate)
	g.DELETE(`terminal/commands/:uuid`, h.QuickCommandDelete)
}

// QuickCommands 快捷命令列表（内置预设 + 自定义）。
//
// @Summary 数据库终端快捷命令列表
// @Description 返回内置只读预设与用户自定义命令；db_type 为空时返回全部类型
// @Tags database
// @Produce json
// @Param db_type query string false "数据库类型(mysql/postgresql/redis/mongodb，空=全部)"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/terminal/commands [get]
func (h *Handler) QuickCommands(c *gin.Context) {
	rows, err := h.svc.ListQuickCommands(c.Query(`db_type`))
	if err != nil {
		respondDatabaseError(c, err, `读取快捷命令失败`)
		return
	}
	response.Success(c, "操作成功", rows)
}

// QuickCommandCreate 新增自定义快捷命令。
//
// @Summary 新增快捷命令
// @Description 新增一条用户自定义命令，点击后由终端页注入当前会话执行
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.DBQuickCommandCreate true "命令内容"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Router /database/terminal/commands [post]
func (h *Handler) QuickCommandCreate(c *gin.Context) {
	var req database.DBQuickCommandCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	view, err := h.svc.CreateQuickCommand(&req)
	if err != nil {
		respondDatabaseError(c, err, `新增快捷命令失败`)
		return
	}
	response.Success(c, "操作成功", view)
}

// QuickCommandUpdate 修改自定义快捷命令。
//
// @Summary 修改快捷命令
// @Description 按 uuid 修改自定义命令，空字段沿用原值；内置预设不可修改
// @Tags database
// @Accept json
// @Produce json
// @Param uuid path string true "命令UUID"
// @Param body body database.DBQuickCommandUpdate true "命令内容"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Router /database/terminal/commands/{uuid} [put]
func (h *Handler) QuickCommandUpdate(c *gin.Context) {
	uuid, ok := params.Uuid(c, "uuid")
	if !ok {
		return
	}
	var req database.DBQuickCommandUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `参数错误`)
		return
	}
	req.Uuid = uuid
	view, err := h.svc.UpdateQuickCommand(&req)
	if err != nil {
		respondDatabaseError(c, err, `修改快捷命令失败`)
		return
	}
	response.Success(c, "操作成功", view)
}

// QuickCommandDelete 删除自定义快捷命令。
//
// @Summary 删除快捷命令
// @Description 按 uuid 删除自定义命令；内置预设不可删除
// @Tags database
// @Produce json
// @Param uuid path string true "命令UUID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法"
// @Router /database/terminal/commands/{uuid} [delete]
func (h *Handler) QuickCommandDelete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "uuid")
	if !ok {
		return
	}
	if err := h.svc.DeleteQuickCommand(uuid); err != nil {
		respondDatabaseError(c, err, `删除快捷命令失败`)
		return
	}
	response.Success(c, "操作成功", nil)
}
