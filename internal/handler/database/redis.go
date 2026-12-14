// redis.go Redis 配置、状态、密码与持久化管理路由。
package database

import (
	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// registerRedis 注册 Redis 子路由。
func (h *Handler) registerRedis(g *gin.RouterGroup) {
	g.GET(`conf`, h.RedisConf)
	g.POST(`conf`, h.RedisConfUpdate)
	g.GET(`status`, h.RedisStatus)
	g.POST(`password`, h.RedisPassword)
	g.GET(`persistence`, h.RedisPersistence)
	g.POST(`persistence`, h.RedisPersistenceUpdate)
}

// RedisConf 读取 Redis 配置。
//
// @Summary Redis 运行配置
// @Description 读取 timeout/maxclients/requirepass/maxmemory
// @Tags database-redis
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/conf [get]
func (h *Handler) RedisConf(c *gin.Context) {
	view, err := h.svc.LoadRedisConf(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询配置失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// RedisConfUpdate 更新 Redis 配置。
//
// @Summary 更新 Redis 运行配置
// @Description CONFIG SET 更新白名单内参数
// @Tags database-redis
// @Accept json
// @Produce json
// @Param body body database.RedisConfUpdate true "配置更新请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/conf [post]
func (h *Handler) RedisConfUpdate(c *gin.Context) {
	var req database.RedisConfUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.UpdateRedisConf(&req); err != nil {
		response.ServerError(c, "更新配置失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// RedisStatus Redis 运行状态。
//
// @Summary Redis 运行状态
// @Description 读取实例关键运行指标
// @Tags database-redis
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/status [get]
func (h *Handler) RedisStatus(c *gin.Context) {
	view, err := h.svc.LoadRedisStatus(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询状态失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// RedisPassword 修改 Redis 密码。
//
// @Summary 修改 Redis 密码
// @Description CONFIG SET requirepass 并更新面板密文
// @Tags database-redis
// @Accept json
// @Produce json
// @Param body body database.ChangeDBPassword true "改密请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/password [post]
func (h *Handler) RedisPassword(c *gin.Context) {
	var req database.ChangeDBPassword
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.ChangeRedisPassword(&req); err != nil {
		response.ServerError(c, "修改密码失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// RedisPersistence 读取持久化配置。
//
// @Summary Redis 持久化配置
// @Description 读取 AOF/RDB 持久化相关配置
// @Tags database-redis
// @Produce json
// @Param database query string true "实例名称"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/persistence [get]
func (h *Handler) RedisPersistence(c *gin.Context) {
	view, err := h.svc.LoadRedisPersistence(c.Query("instance_uuid"))
	if err != nil {
		response.ServerError(c, "查询持久化配置失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// RedisPersistenceUpdate 更新持久化配置。
//
// @Summary 更新 Redis 持久化配置
// @Description 更新 AOF/RDB 持久化参数
// @Tags database-redis
// @Accept json
// @Produce json
// @Param body body database.RedisPersistenceUpdate true "持久化更新请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/redis/persistence [post]
func (h *Handler) RedisPersistenceUpdate(c *gin.Context) {
	var req database.RedisPersistenceUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.UpdateRedisPersistence(&req); err != nil {
		response.ServerError(c, "更新持久化配置失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
