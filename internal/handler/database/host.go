// host.go 数据库管理域：宿主机服务纳管路由（发现 / 一键纳管 / 服务操作）。
package database

import (
	"errors"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	dbservice "cnb.cool/liumou178/GoPanel/internal/service/database"
	servicemgrsvc "cnb.cool/liumou178/GoPanel/internal/service/servicemgr"
	"cnb.cool/liuyi178/library/response"
)

// registerHost 注册宿主机服务纳管路由。
func (h *Handler) registerHost(g *gin.RouterGroup) {
	g.GET(`host-services`, h.HostServices)
	g.POST(`host-adopt`, h.AdoptHost)
	g.POST(`/:id/service`, h.InstanceServiceAction)
}

// HostServices 宿主机数据库服务探测（native + docker 两种形态）。
//
// @Summary 宿主机数据库服务探测
// @Description 探测本机安装/运行的数据库服务（MySQL/MariaDB/PostgreSQL/Redis/Valkey/MongoDB），返回安装、运行、端口监听与纳管状态
// @Tags database
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /database/host-services [get]
func (h *Handler) HostServices(c *gin.Context) {
	rows, err := h.svc.HostServices()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "探测宿主机数据库服务失败", err)
		return
	}
	response.Success(c, "操作成功", rows)
}

// AdoptHost 一键纳管宿主机数据库服务。
//
// @Summary 一键纳管宿主机数据库服务
// @Description 将本机检测到的数据库服务（宿主机 systemd 安装或容器运行）注册为数据库实例，注册前先做连接测试
// @Tags database
// @Accept json
// @Produce json
// @Param body body database.HostAdopt true "纳管请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/host-adopt [post]
func (h *Handler) AdoptHost(c *gin.Context) {
	var req database.HostAdopt
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.AdoptHostService(&req)
	if err != nil {
		respondDatabaseError(c, err, "纳管失败")
		return
	}
	response.Success(c, "操作成功", view)
}

// InstanceServiceAction 对实例绑定的宿主机服务执行 systemd 操作。
//
// @Summary 实例宿主机服务操作
// @Description 对 host 来源实例绑定的 systemd 服务执行 start/stop/restart/reload/enable/disable
// @Tags database
// @Accept json
// @Produce json
// @Param id path int true "实例ID"
// @Param body body database.HostServiceAction true "操作请求"
// @Success 200 {object} response.Response "操作成功"
// @Router /database/{id}/service [post]
func (h *Handler) InstanceServiceAction(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	var req database.HostServiceAction
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	view, err := h.svc.InstanceServiceAction(uuid, req.Action)
	if err != nil {
		switch {
		case errors.Is(err, dbservice.ErrNotFound), errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "实例不存在")
		case errors.Is(err, servicemgrsvc.ErrNotFound):
			response.NotFound(c, "服务不在管理清单内")
		default:
			response.BadRequest(c, err.Error())
		}
		return
	}
	response.Success(c, "操作成功", view)
}
