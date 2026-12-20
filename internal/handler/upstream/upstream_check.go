// upstream_check.go 上游健康检测接口：全量检测与单组针对性检测。
//
// 真正拨测节点并落库在线状态，前端健康检测入口统一走这里。
package upstream

import (
	"errors"

	"github.com/gin-gonic/gin"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// CheckAll 全量检测全部启用的上游。
//
// @Summary 全量检测上游
// @Description 并发探测全部启用上游的启用节点（TCP 拨测 + 可选 HTTP 健康路径），结果落库
// @Tags upstream
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upstream/check [post]
func (h *Handler) CheckAll(c *gin.Context) {
	summary, err := h.svc.CheckAll()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "全量检测上游失败", err)
		return
	}
	response.Success(c, "操作成功", summary)
}

// Check 单组针对性检测。
//
// @Summary 检测单个上游
// @Description 并发探测指定上游的全部启用节点并落库，返回逐节点结果（含耗时与失败原因）
// @Tags upstream
// @Produce json
// @Param id path int true "上游ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "上游不存在"
// @Router /upstream/{id}/check [post]
func (h *Handler) Check(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	result, err := h.svc.CheckUpstream(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "上游不存在")
			return
		}
		_ = c.Error(err)
		httperr.Failure(c, "检测上游失败", err)
		return
	}
	response.Success(c, "操作成功", result)
}

// NodeCheck 单节点针对性检测（节点管理页行内按钮）。
//
// @Summary 检测单个后端节点
// @Description 对指定节点资源做 TCP 拨测并落库在线状态，返回探测结果
// @Tags upstream
// @Produce json
// @Param nodeID path int true "节点ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "节点不存在"
// @Router /upstream/nodes/{nodeID}/check [post]
func (h *Handler) NodeCheck(c *gin.Context) {
	uuid, ok := params.Uuid(c, "nodeID")
	if !ok {
		return
	}
	result, err := h.svc.CheckNode(uuid)
	if err != nil {
		if errors.Is(err, berrors.ErrNotFound) {
			response.NotFound(c, "节点不存在")
			return
		}
		_ = c.Error(err)
		httperr.Failure(c, "检测节点失败", err)
		return
	}
	response.Success(c, "操作成功", result)
}
