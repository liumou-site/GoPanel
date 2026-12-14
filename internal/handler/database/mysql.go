// mysql.go MySQL/MariaDB 数据库管理路由。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
)

// registerMysql 注册 MySQL 子路由。
func (h *Handler) registerMysql(g *gin.RouterGroup) {
	g.GET(`dbs`, h.MysqlDBs)
	g.POST(`db`, h.MysqlDBCreate)
	g.POST(`db/delete`, h.MysqlDBDelete)
	g.GET(`users`, h.MysqlUsers)
	g.POST(`user`, h.MysqlUserCreate)
	g.POST(`user/update`, h.MysqlUserUpdate)
	g.POST(`user/password`, h.MysqlUserPassword)
	g.POST(`user/delete`, h.MysqlUserDelete)
	g.POST(`grant`, h.MysqlGrant)
	g.POST(`grant/delete`, h.MysqlGrantDelete)
	g.GET(`status`, h.MysqlStatus)
	g.GET(`variables`, h.MysqlVariables)
	g.POST(`variables`, h.MysqlVariablesUpdate)
	g.GET(`formats`, h.MysqlFormats)
	g.GET(`remote-access`, h.MysqlRemoteAccess)
}

// MysqlDBs MySQL 数据库列表。
//
// @Summary MySQL 数据库列表
// @Description 分页查询实例内的数据库记录
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Param keyword query string false "库名关键字"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /database/mysql/dbs [get]
func (h *Handler) MysqlDBs(c *gin.Context) {
	query := &database.MysqlQueryRequest{
		InstanceUuid: c.Query("instance_uuid"),
		Keyword:      c.Query("keyword"),
		Page:         atoi(c, "page"),
		Size:         atoi(c, "size"),
	}
	if strings.Compare(query.InstanceUuid, ``) == 0 {
		response.BadRequest(c, "实例UUID不能为空")
		return
	}
	rows, total, err := h.svc.LoadMysqlDBs(query)
	if err != nil {
		response.ServerError(c, "查询失败："+err.Error())
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// MysqlDBCreate 创建 MySQL 数据库。
//
// @Summary 创建 MySQL 数据库
// @Description 在实例上创建数据库（可选同时建账号并授权）
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlDBCreate true "建库请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/db [post]
func (h *Handler) MysqlDBCreate(c *gin.Context) {
	var req database.MysqlDBCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreateMysqlDB(&req); err != nil {
		response.ServerError(c, "建库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlDBDelete 删除 MySQL 数据库。
//
// @Summary 删除 MySQL 数据库
// @Description 删除实例上的数据库及面板记录
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlDBDelete true "删库请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/db/delete [post]
func (h *Handler) MysqlDBDelete(c *gin.Context) {
	var req database.MysqlDBDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeleteMysqlDB(&req); err != nil {
		response.ServerError(c, "删库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// atoi 解析分页查询参数（非法输入回退 0，由 QueryRequest.Normalize 兜默认值）。
// ID 解析统一走 internal/handler/params（严格 ParseUint，非法即 400）。
func atoi(c *gin.Context, name string) int {
	return params.Int(c, name, 0)
}
