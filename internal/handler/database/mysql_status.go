// mysql_status.go MySQL/MariaDB 状态、参数、字符集与远程访问路由。
package database

import (
	"errors"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
)

// MysqlStatus MySQL 运行状态。
//
// @Summary MySQL 运行状态
// @Description 读取实例关键运行指标
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/status [get]
func (h *Handler) MysqlStatus(c *gin.Context) {
	status, err := h.svc.LoadMysqlStatus(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询状态失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", status)
}

// MysqlVariables MySQL 运行参数。
//
// @Summary MySQL 运行参数
// @Description 读取实例运行参数
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/variables [get]
func (h *Handler) MysqlVariables(c *gin.Context) {
	rows, err := h.svc.LoadMysqlVariables(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询参数失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// MysqlVariablesUpdate 更新 MySQL 运行参数。
//
// @Summary 更新 MySQL 运行参数
// @Description 批量 SET GLOBAL 更新白名单内参数
// @Tags database-mysql
// @Accept json
// @Produce json
// @Param body body database.MysqlVariablesUpdate true "参数更新请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/variables [post]
func (h *Handler) MysqlVariablesUpdate(c *gin.Context) {
	var req database.MysqlVariablesUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.UpdateMysqlVariables(&req); err != nil {
		response.ServerError(c, "更新参数失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// MysqlFormats 字符集选项。
//
// @Summary MySQL 字符集选项
// @Description 读取实例支持的字符集与排序规则
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/formats [get]
func (h *Handler) MysqlFormats(c *gin.Context) {
	rows, err := h.svc.LoadMysqlFormatOptions(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询字符集失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", rows)
}

// MysqlRemoteAccess root 远程访问状态。
//
// @Summary MySQL root 远程访问状态
// @Description 查询 root 是否允许远程主机访问
// @Tags database-mysql
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/mysql/remote-access [get]
func (h *Handler) MysqlRemoteAccess(c *gin.Context) {
	enabled, err := h.svc.LoadMysqlRemoteAccess(c.Query("instance_uuid"))
	if err != nil {
		if errors.Is(err, dbservice.ErrNotFound) {
			response.NotFound(c, "实例不存在")
			return
		}
		response.ServerError(c, "查询失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", database.RemoteAccessResponse{Enabled: enabled})
}
