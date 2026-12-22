// Package database 数据库管理域 gin 路由处理。
//
// 功能参考 1Panel agent/router/ro_database.go：数据库实例（远程/本机容器）
// 的创建、编辑、删除、连接测试、容器探测、备份与恢复，以及
// MySQL/MariaDB、PostgreSQL、Redis、MongoDB 的库与账号管理。
package database

import (
	"errors"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
	"cnb.cool/liuyi178/library/response"
)

// Handler 数据库管理域路由处理器。
type Handler struct {
	svc *dbservice.Service // 数据库业务服务
}

// New 创建数据库处理器。
func New(svc *dbservice.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录，前缀由 server.go 拼接）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`options`, h.Options)
	g.GET(`list`, h.Index)
	g.POST(`check`, h.Check)
	g.POST(``, h.Add)
	g.PUT(`/:id`, h.Edit)
	g.DELETE(`/:id`, h.Delete)
	g.GET(`containers`, h.Containers)
	g.GET(`monitor`, h.Monitor)
	g.POST(`sync/:type`, h.Sync)
	g.POST(`sync_users/:type`, h.SyncUsers)
	g.GET(`backups`, h.Backups)
	g.POST(`backup`, h.Backup)
	g.POST(`recover`, h.Recover)
	g.DELETE(`backup`, h.BackupDelete)
	h.registerTerminal(g)
	h.registerHost(g)
	h.registerMysql(g.Group(`mysql`))
	h.registerPostgresql(g.Group(`postgresql`))
	h.registerRedis(g.Group(`redis`))
	h.registerMongodb(g.Group(`mongodb`))
}

// Options 下拉选项。
//
// @Summary 数据库实例下拉选项
// @Description 按类型返回全部数据库实例（供库/账号管理页选择）
// @Tags database
// @Produce json
// @Param type query string false "数据库类型(mysql/postgresql/redis/mongodb，空=全部)"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/options [get]
func (h *Handler) Options(c *gin.Context) {
	logger.Debug(`数据库实例选项查询`, zap.String(`type`, c.Query("type")), zap.String(`request_id`, requestid.FromContext(c)))
	rows, err := h.svc.Options(c.Query("type"))
	if err != nil {
		logger.Error(`数据库实例选项查询失败`,
			zap.String(`type`, c.Query("type")),
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.Error(err))
		_ = c.Error(err)
		httperr.Failure(c, "查询实例选项失败", err)
		return
	}
	logger.Debug(`数据库实例选项查询完成`, zap.Int(`count`, len(rows)), zap.String(`request_id`, requestid.FromContext(c)))
	response.Success(c, "操作成功", rows)
}

// Index 分页查询实例。
//
// @Summary 数据库实例列表
// @Description 分页查询数据库实例（连接配置）
// @Tags database
// @Produce json
// @Param keyword query string false "名称/地址关键字"
// @Param type query string false "数据库类型"
// @Param from query string false "来源(local/remote)"
// @Param page query int false "页码"
// @Param size query int false "每页数量"
// @Success 200 {object} response.ListResponse "操作成功"
// @Router /database/list [get]
func (h *Handler) Index(c *gin.Context) {
	query := &database.QueryRequest{
		Keyword: c.Query("keyword"),
		Type:    c.Query("type"),
		From:    c.Query("from"),
		Page:    atoi(c, "page"),
		Size:    atoi(c, "size"),
	}
	rows, total, err := h.svc.Search(query)
	if err != nil {
		logger.Error(`数据库实例列表查询失败`,
			zap.String(`keyword`, query.Keyword),
			zap.String(`type`, query.Type),
			zap.Int(`page`, query.Page),
			zap.Int(`size`, query.Size),
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.Error(err))
		_ = c.Error(err)
		httperr.Failure(c, "查询数据库实例失败", err)
		return
	}
	logger.Debug(`数据库实例列表查询完成`,
		zap.Int64(`total`, total),
		zap.String(`keyword`, query.Keyword),
		zap.String(`type`, query.Type),
		zap.String(`request_id`, requestid.FromContext(c)))
	response.Success(c, "查询成功", response.NewListResponse(response.ListParams{Items: rows, Total: total, Page: query.Page, PageSize: query.Size}))
}

// Check 连接测试。
//
// @Summary 数据库连接测试
// @Description 校验数据库连接信息是否可用
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.DBCheck true "连接信息"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/check [post]
func (h *Handler) Check(c *gin.Context) {
	var req database.DBCheck
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	if err := h.svc.Check(&req); err != nil {
		// 连接测试单独用 400 + 原文：这是「诊断」接口，用户要的就是底层报错
		// （拒绝连接 / 认证失败 / 超时），套一层业务码反而挡住细节。
		response.BadRequest(c, "连接失败："+err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}

// Add 新增实例。
//
// @Summary 新增数据库实例
// @Description 校验连接后保存数据库实例配置（密码加密落库）
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.DatabaseCreate true "实例配置"
// @Success 200 {object} response.Response "操作成功"
// @Router /database [post]
func (h *Handler) Add(c *gin.Context) {
	var req database.DatabaseCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.Create(&req)
	if err != nil {
		// 创建要走「连接测试」，失败原因可能是容器没跑、地址写错、密码不对，
		// 这些都带业务错误码（见 service 层），统一由 respondDatabaseError 翻译。
		respondDatabaseError(c, err, "创建实例失败")
		return
	}
	response.Success(c, "操作成功", view)
}

// Edit 编辑实例。
//
// @Summary 编辑数据库实例
// @Description 更新实例配置（密码/证书留空沿用原值，并重新校验连接）
// @Tags database
// @Accept json
// @Produce json
// @Param id path int true "实例ID"
// @Param body body database.DatabaseUpdate true "实例配置"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/{id} [put]
func (h *Handler) Edit(c *gin.Context) {
	var req database.DatabaseUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	req.Uuid = uuid
	view, err := h.svc.Update(&req)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// Delete 删除实例。
//
// @Summary 删除数据库实例
// @Description 级联清理库记录/账号/授权后删除实例
// @Tags database
// @Accept json
// @Produce json
// @Param id path int true "实例ID"
// @Param force query bool false "强制删除"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/{id} [delete]
func (h *Handler) Delete(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	req := &database.DatabaseDelete{Uuid: uuid, ForceDelete: strings.EqualFold(c.Query("force"), "true")}
	if err := h.svc.Delete(req); err != nil {
		if errors.Is(err, dbservice.ErrNotFound) {
			response.NotFound(c, "实例不存在")
			return
		}
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", nil)
}
