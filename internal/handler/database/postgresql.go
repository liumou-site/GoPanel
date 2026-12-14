// postgresql.go PostgreSQL 库与账号管理路由。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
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
func (h *Handler) PgDBs(c *gin.Context) {
	query := &database.PgQueryRequest{
		InstanceUuid: c.Query("instance_uuid"),
		Keyword:      c.Query("keyword"),
		Page:         atoi(c, "page"),
		Size:         atoi(c, "size"),
	}
	if strings.Compare(query.InstanceUuid, ``) == 0 {
		response.BadRequest(c, "实例UUID不能为空")
		return
	}
	rows, total, err := h.svc.LoadPgDBs(query)
	if err != nil {
		response.ServerError(c, "查询失败："+err.Error())
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// PgDBCreate 创建 PostgreSQL 数据库。
func (h *Handler) PgDBCreate(c *gin.Context) {
	var req database.PostgresqlDBCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreatePgDB(&req); err != nil {
		response.ServerError(c, "建库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// PgDBDelete 删除 PostgreSQL 数据库。
func (h *Handler) PgDBDelete(c *gin.Context) {
	var req database.PostgresqlDBDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeletePgDB(&req); err != nil {
		response.ServerError(c, "删库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// PgUsers PostgreSQL 用户列表。
func (h *Handler) PgUsers(c *gin.Context) {
	rows, err := h.svc.ListPgUsers(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询用户失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// PgUserCreate 创建 PostgreSQL 用户。
func (h *Handler) PgUserCreate(c *gin.Context) {
	var req database.PostgresqlUserCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreatePgUser(&req); err != nil {
		response.ServerError(c, "创建用户失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// PgUserPassword 修改 PostgreSQL 用户密码。
func (h *Handler) PgUserPassword(c *gin.Context) {
	var req database.PostgresqlUserPassword
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangePgUserPassword(&req); err != nil {
		response.ServerError(c, "修改密码失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// PgUserDelete 删除 PostgreSQL 用户。
func (h *Handler) PgUserDelete(c *gin.Context) {
	var req database.PostgresqlUserDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeletePgUser(&req); err != nil {
		response.ServerError(c, "删除用户失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// PgPrivileges 变更 PostgreSQL 用户权限。
func (h *Handler) PgPrivileges(c *gin.Context) {
	var req database.PostgresqlPrivileges
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangePgUserPrivileges(&req); err != nil {
		response.ServerError(c, "变更权限失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
