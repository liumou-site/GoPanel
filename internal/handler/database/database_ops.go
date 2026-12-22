// database_ops.go 数据库实例容器探测、同步与备份恢复路由处理。
package database

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
	"cnb.cool/liuyi178/library/response"
)

// Containers 本机容器探测。
//
// @Summary 探测本机数据库容器
// @Description 按类型列出本机 Docker 中运行中的数据库容器
// @Tags database
// @Produce json
// @Param type query string true "数据库类型"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/containers [get]
func (h *Handler) Containers(c *gin.Context) {
	rows, err := h.svc.ContainerDetect(c.Query("type"))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// Sync 同步库列表（mysql/postgresql/mongodb）。
//
// @Summary 同步数据库列表
// @Description 将实例内实际存在的数据库同步到面板记录
// @Tags database
// @Produce json
// @Param type path string true "数据库类型(mysql/postgresql/mongodb)"
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/sync/{type} [post]
func (h *Handler) Sync(c *gin.Context) {
	instanceUuid := c.Query("instance_uuid")
	if strings.Compare(instanceUuid, ``) == 0 {
		response.BadRequest(c, "实例UUID不能为空")
		return
	}
	var err error
	switch c.Param("type") {
	case "mysql", "mariadb":
		err = h.svc.SyncMysqlFromRemote(instanceUuid)
	case "postgresql":
		err = h.svc.SyncPgFromRemote(instanceUuid)
	case "mongodb":
		err = h.svc.SyncMongoFromRemote(instanceUuid)
	default:
		response.BadRequest(c, "不支持的数据库类型")
		return
	}
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// SyncUsers 同步用户列表（mysql/postgresql）。
//
// @Summary 同步数据库用户
// @Description 将实例内实际存在的账号/用户同步到面板记录（补齐缺失的本地账号元数据）
// @Tags database
// @Produce json
// @Param type path string true "数据库类型(mysql/postgresql)"
// @Param instance_uuid query string true "实例UUID"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/sync_users/{type} [post]
func (h *Handler) SyncUsers(c *gin.Context) {
	instanceUuid := c.Query("instance_uuid")
	if strings.Compare(instanceUuid, ``) == 0 {
		response.BadRequest(c, "实例UUID不能为空")
		return
	}
	var err error
	switch c.Param("type") {
	case "mysql", "mariadb":
		err = h.svc.SyncMysqlUsersFromRemote(instanceUuid)
	case "postgresql":
		err = h.svc.SyncPgUsersFromRemote(instanceUuid)
	default:
		response.BadRequest(c, "不支持的数据库类型")
		return
	}
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// Backups 备份文件列表。
//
// @Summary 备份文件列表
// @Description 列出实例的备份文件
// @Tags database
// @Produce json
// @Param type query string true "数据库类型"
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/backups [get]
func (h *Handler) Backups(c *gin.Context) {
	rows, err := h.svc.Backups(c.Query("type"), c.Query("database"))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// Backup 执行备份。
//
// @Summary 执行数据库备份
// @Description 备份数据库到 data/backup/database 目录
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.BackupCreate true "备份请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/backup [post]
func (h *Handler) Backup(c *gin.Context) {
	var req database.BackupCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	file, err := h.svc.Backup(&req)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", database.BackupFileNameResponse{FileName: file})
}

// Recover 从备份恢复。
//
// @Summary 从备份恢复数据库
// @Description 使用备份文件恢复目标库
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.BackupRecover true "恢复请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/recover [post]
func (h *Handler) Recover(c *gin.Context) {
	var req database.BackupRecover
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Recover(&req); err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}

// BackupDelete 删除备份文件。
//
// @Summary 删除备份文件
// @Description 按文件名删除实例备份
// @Tags database
// @Produce json
// @Param type query string true "数据库类型"
// @Param database query string true "实例名称"
// @Param file_name query string true "备份文件名"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/backup [delete]
func (h *Handler) BackupDelete(c *gin.Context) {
	if err := h.svc.BackupDelete(c.Query("type"), c.Query("database"), c.Query("file_name")); err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}
