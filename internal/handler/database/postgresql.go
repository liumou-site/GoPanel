// postgresql.go PostgreSQL 库与账号管理路由。
package database

import (
	database "cnb.cool/liumou.site/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
)

// registerPostgresql 注册 PostgreSQL 子路由。
func (h *Handler) registerPostgresql(g *gin.RouterGroup) {
	g.GET(`dbs`, h.PgDBs)
	g.POST(`db`, h.PgDBCreate)
	g.POST(`db/delete`, h.PgDBDelete)
	g.GET(`users`, h.PgUsers)
	g.POST(`user`, h.PgUserCreate)
	g.POST(`user/password`, h.PgUserPassword)
	g.POST(`user/delete`, h.PgUserDelete)
	g.POST(`privileges`, h.PgPrivileges)
}

// PgDBs PostgreSQL 数据库列表。
//
// @Summary PostgreSQL 数据库列表
// @Description 分页查询实例内的数据库记录
// @Tags database-postgresql
// @Produce json
// @Param database query string true "实例名称"
// @Param keyword query string false "库名关键字"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListEnvelope "操作成功"
// @Router /database/postgresql/dbs [get]
func (h *Handler) PgDBs(c *gin.Context) {
	query := &database.PgQueryRequest{
		Database: c.Query("database"),
		Keyword:  c.Query("keyword"),
		Page:     atoi(c, "page"),
		Size:     atoi(c, "size"),
	}
	if query.Database == `` {
		response.BadRequest(c, "实例名称不能为空")
		return
	}
	rows, total, err := h.svc.LoadPgDBs(query)
	if err != nil {
		response.ServerError(c, "查询失败："+err.Error())
		return
	}
	response.List(c, &response.ListParams{List: rows, Total: total, Page: query.Page, Size: query.Size})
}

// PgDBCreate 创建 PostgreSQL 数据库。
//
// @Summary 创建 PostgreSQL 数据库
// @Description 在实例上创建数据库（可选同时建用户并授权）
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.PostgresqlDBCreate true "建库请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/db [post]
func (h *Handler) PgDBCreate(c *gin.Context) {
	var req database.PostgresqlDBCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreatePgDB(&req); err != nil {
		response.ServerError(c, "建库失败："+err.Error())
		return
	}
	response.OK(c, nil)
}

// PgDBDelete 删除 PostgreSQL 数据库。
//
// @Summary 删除 PostgreSQL 数据库
// @Description 删除实例上的数据库及面板记录
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.PostgresqlDBDelete true "删库请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/db/delete [post]
func (h *Handler) PgDBDelete(c *gin.Context) {
	var req database.PostgresqlDBDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeletePgDB(&req); err != nil {
		response.ServerError(c, "删库失败："+err.Error())
		return
	}
	response.OK(c, nil)
}

// PgUsers PostgreSQL 用户列表。
//
// @Summary PostgreSQL 用户列表
// @Description 列出实例内全部用户
// @Tags database-postgresql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/users [get]
func (h *Handler) PgUsers(c *gin.Context) {
	rows, err := h.svc.ListPgUsers(c.Query("database"))
	if err != nil {
		response.ServerError(c, "查询用户失败："+err.Error())
		return
	}
	response.OK(c, rows)
}

// PgUserCreate 创建 PostgreSQL 用户。
//
// @Summary 创建 PostgreSQL 用户
// @Description 创建用户（可选超级用户）
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.PostgresqlDBCreate true "建用户请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/user [post]
func (h *Handler) PgUserCreate(c *gin.Context) {
	var req database.PostgresqlDBCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreatePgUser(req.Database, req.Username, req.Password, req.SuperUser); err != nil {
		response.ServerError(c, "创建用户失败："+err.Error())
		return
	}
	response.OK(c, nil)
}

// PgUserPassword 修改 PostgreSQL 用户密码。
//
// @Summary 修改 PostgreSQL 用户密码
// @Description 修改用户密码并同步面板密文
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserPassword true "改密请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/user/password [post]
func (h *Handler) PgUserPassword(c *gin.Context) {
	var req database.MysqlUserPassword
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangePgUserPassword(req.Database, req.Username, req.Password); err != nil {
		response.ServerError(c, "修改密码失败："+err.Error())
		return
	}
	response.OK(c, nil)
}

// PgUserDelete 删除 PostgreSQL 用户。
//
// @Summary 删除 PostgreSQL 用户
// @Description 删除用户及面板记录
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserDelete true "删用户请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/user/delete [post]
func (h *Handler) PgUserDelete(c *gin.Context) {
	var req database.MysqlUserDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeletePgUser(req.Database, req.Username); err != nil {
		response.ServerError(c, "删除用户失败："+err.Error())
		return
	}
	response.OK(c, nil)
}

// PgPrivileges 变更 PostgreSQL 用户权限。
//
// @Summary 变更 PostgreSQL 用户权限
// @Description 变更用户超级用户权限
// @Tags database-postgresql
// @Accept json
// @Produce json
// @Param body body database.PostgresqlPrivileges true "权限变更请求"
// @Success 200 {object} response.Body "操作成功"
// @Router /database/postgresql/privileges [post]
func (h *Handler) PgPrivileges(c *gin.Context) {
	var req database.PostgresqlPrivileges
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangePgUserPrivileges(&req); err != nil {
		response.ServerError(c, "变更权限失败："+err.Error())
		return
	}
	response.OK(c, nil)
}
