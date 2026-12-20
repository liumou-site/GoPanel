// metric.go 节点性能监控的历史数据接口（表 node_metric 的查询侧）。
package hostnode

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// Metrics 查询节点历史性能指标（按区间分桶聚合）。
//
// @Summary 节点历史性能指标
// @Description 返回指定节点的历史性能曲线（CPU/内存/磁盘使用率、负载、网络速率），按最大 240 个点分桶聚合；区间可选 1h / 6h / 24h / 7d，缺省 1h
// @Tags hostnode
// @Produce json
// @Param id path string true "节点UUID"
// @Param range query string false "时间区间：1h / 6h / 24h / 7d（缺省 1h）"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "区间非法"
// @Failure 404 {object} response.Response "节点不存在"
// @Router /hostnode/{id}/metrics [get]
func (h *Handler) Metrics(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	series, err := h.svc.History(uuid, c.Query("range"))
	if err != nil {
		switch {
		case errors.Is(err, berrors.ErrInvalidInput):
			response.BadRequest(c, "时间区间非法，可选 1h / 6h / 24h / 7d")
		case errors.Is(err, berrors.ErrNotFound):
			response.NotFound(c, "节点不存在")
		default:
			_ = c.Error(err)
			httperr.Failure(c, "查询节点历史指标失败", err)
		}
		return
	}
	response.Success(c, "操作成功", series)
}
