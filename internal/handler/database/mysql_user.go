// mysql_user.go MySQL/MariaDB 账号与授权路由。
package database

import (
	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// MysqlUsers MySQL 账号列表。
//
// @Summary MySQL 账号列表
// @Description 列出实例内全部账号（合并面板元数据）
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/users [get]
func (h *Handler) MysqlUsers(c *gin.Context) {
	rows, err := h.svc.ListMysqlUsers(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询账号失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// MysqlUserCreate 创建 MySQL 账号。
//
// @Summary 创建 MySQL 账号
// @Description 创建账号并可授权初始库
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserCreate true "建账号请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/user [post]
func (h *Handler) MysqlUserCreate(c *gin.Context) {
	var req database.MysqlUserCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.CreateMysqlUser(&req); err != nil {
		response.ServerError(c, "创建账号失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlUserUpdate 更新 MySQL 账号。
//
// @Summary 更新 MySQL 账号
// @Description 修改账号主机与描述
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserUpdate true "更新请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/user/update [post]
func (h *Handler) MysqlUserUpdate(c *gin.Context) {
	var req database.MysqlUserUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.UpdateMysqlUser(&req); err != nil {
		response.ServerError(c, "更新账号失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlUserPassword 修改 MySQL 账号密码。
//
// @Summary 修改 MySQL 账号密码
// @Description 修改账号密码并同步面板密文
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserPassword true "改密请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/user/password [post]
func (h *Handler) MysqlUserPassword(c *gin.Context) {
	var req database.MysqlUserPassword
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangeMysqlUserPassword(&req); err != nil {
		response.ServerError(c, "修改密码失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlUserDelete 删除 MySQL 账号。
//
// @Summary 删除 MySQL 账号
// @Description 删除账号及面板授权记录
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlUserDelete true "删账号请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/user/delete [post]
func (h *Handler) MysqlUserDelete(c *gin.Context) {
	var req database.MysqlUserDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.DeleteMysqlUser(&req); err != nil {
		response.ServerError(c, "删除账号失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlGrant 授权 MySQL 账号。
//
// @Summary 授权 MySQL 账号
// @Description 授权账号访问指定库
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlGrantCreate true "授权请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/grant [post]
func (h *Handler) MysqlGrant(c *gin.Context) {
	var req database.MysqlGrantCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.GrantMysqlUser(&req); err != nil {
		response.ServerError(c, "授权失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlGrantDelete 回收 MySQL 授权。
//
// @Summary 回收 MySQL 授权
// @Description 回收账号对指定库的授权
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlGrantDelete true "回收请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/grant/delete [post]
func (h *Handler) MysqlGrantDelete(c *gin.Context) {
	var req database.MysqlGrantDelete
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.RevokeMysqlGrant(&req); err != nil {
		response.ServerError(c, "回收授权失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
