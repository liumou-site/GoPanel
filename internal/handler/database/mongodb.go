// mongodb.go MongoDB 库、账号与权限管理路由。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// registerMongodb 注册 MongoDB 子路由。
func (h *Handler) registerMongodb(g *gin.RouterGroup) {
	g.GET(`dbs`, h.MongoDBs)
	g.POST(`db`, h.MongoDBCreate)
	g.POST(`db/delete`, h.MongoDBDelete)
	g.POST(`bind`, h.MongoBind)
	g.POST(`password`, h.MongoPassword)
	g.POST(`privileges`, h.MongoPrivileges)
	g.GET(`privileges`, h.MongoPrivilegesLoad)
}

// MongoDBs MongoDB 数据库列表。
//
// @Summary MongoDB 数据库列表
// @Description 分页查询实例内的数据库记录
// @Tags database-mongodb
// @Produce json
// @Param database query string true "实例名称"
// @Param keyword query string false "库名关键字"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /database/mongodb/dbs [get]
func (h *Handler) MongoDBs(c *gin.Context) {
	query := &database.MongoQueryRequest{
		InstanceUuid: c.Query("instance_uuid"),
		Keyword:      c.Query("keyword"),
		Page:         atoi(c, "page"),
		Size:         atoi(c, "size"),
	}
	if strings.Compare(query.InstanceUuid, ``) == 0 {
		response.BadRequest(c, "实例UUID不能为空")
		return
	}
	rows, total, err := h.svc.LoadMongoDBs(query)
	if err != nil {
		response.ServerError(c, "查询失败："+err.Error())
		return
	}
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// MongoDBCreate 创建 MongoDB 数据库。
//
// @Summary 创建 MongoDB 数据库
// @Description 创建数据库并绑定账号
// @Tags database-mongodb
// @Accept json
// @Produce json
// @Param body body database.MongodbDBCreate true "建库请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/db [post]
func (h *Handler) MongoDBCreate(c *gin.Context) {
	var req database.MongodbDBCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreateMongoDB(&req); err != nil {
		response.ServerError(c, "建库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MongoDBDelete 删除 MongoDB 数据库。
//
// @Summary 删除 MongoDB 数据库
// @Description 删除实例上的数据库及面板记录
// @Tags database-mongodb
// @Accept json
// @Produce json
// @Param body body database.MongodbDBDelete true "删库请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/db/delete [post]
func (h *Handler) MongoDBDelete(c *gin.Context) {
	var req database.MongodbDBDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeleteMongoDB(&req); err != nil {
		response.ServerError(c, "删库失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MongoBind 绑定账号到库。
//
// @Summary 绑定 MongoDB 账号
// @Description 为库创建账号并授权
// @Tags database-mongodb
// @Accept json
// @Produce json
// @Param body body database.MongodbBind true "绑定请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/bind [post]
func (h *Handler) MongoBind(c *gin.Context) {
	var req database.MongodbBind
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.BindMongoUser(&req); err != nil {
		response.ServerError(c, "绑定失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MongoPassword 修改 MongoDB 账号密码。
//
// @Summary 修改 MongoDB 账号密码
// @Description 修改库绑定账号的密码
// @Tags database-mongodb
// @Accept json
// @Produce json
// @Param body body database.MongodbPassword true "改密请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/password [post]
func (h *Handler) MongoPassword(c *gin.Context) {
	var req database.MongodbPassword
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangeMongoPassword(&req); err != nil {
		response.ServerError(c, "修改密码失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MongoPrivileges 变更 MongoDB 账号权限。
//
// @Summary 变更 MongoDB 账号权限
// @Description 修改库绑定账号的角色权限
// @Tags database-mongodb
// @Accept json
// @Produce json
// @Param body body database.MongodbPrivileges true "权限变更请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/privileges [post]
func (h *Handler) MongoPrivileges(c *gin.Context) {
	var req database.MongodbPrivileges
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangeMongoPrivileges(&req); err != nil {
		response.ServerError(c, "变更权限失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MongoPrivilegesLoad 读取 MongoDB 账号权限。
//
// @Summary 读取 MongoDB 账号权限
// @Description 查询库绑定账号的角色权限
// @Tags database-mongodb
// @Produce json
// @Param database query string true "实例名称"
// @Param name query string true "库名"
// @Param username query string true "用户名"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mongodb/privileges [get]
func (h *Handler) MongoPrivilegesLoad(c *gin.Context) {
	perm, err := h.svc.LoadMongoPrivileges(c.Query("instance_uuid"), c.Query("name"), c.Query("user_uuid"))
	if err != nil {
		response.ServerError(c, "查询权限失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", database.MongoPrivilegesResponse{Permission: perm})
}
