// monitor.go 数据库实例监控路由。
//
// 监控以实例为单位，local（本机容器）/ host（宿主机安装）/ remote（远程连接）
// 走同一套采集逻辑，指标分组由数据库类型决定（MySQL/MariaDB、PostgreSQL、
// Redis/Valkey、MongoDB 各不相同）。
package database

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/requestid"
	"cnb.cool/liuyi178/library/response"
)

// Monitor 数据库实例监控。
//
// @Summary 数据库实例监控
// @Description 按实例返回运行指标；不区分本机容器/宿主机/远程，指标随实际数据库类型变化
// @Tags database
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /database/monitor [get]
func (h *Handler) Monitor(c *gin.Context) {
	rows, err := h.svc.MonitorInstances(c.Request.Context())
	if err != nil {
		logger.Error(`数据库监控采集失败`,
			zap.String(`request_id`, requestid.FromContext(c)),
			zap.Error(err))
		_ = c.Error(err)
		httperr.Failure(c, "查询数据库监控失败", err)
		return
	}
	logger.Debug(`数据库监控采集完成`,
		zap.Int(`count`, len(rows)),
		zap.String(`request_id`, requestid.FromContext(c)))
	response.Success(c, "操作成功", rows)
}
