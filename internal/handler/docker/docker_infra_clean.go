// 网络 / 卷 / 停止容器清理接口。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/docker"
)

// InfraClean 清理候选查询（容器 / 网络 / 卷）。
//
// @Summary 清理候选查询
// @Description 返回清理候选：kind=container 为停止的容器（exited/created/dead），network 为未使用网络，volume 为未使用卷
// @Tags docker
// @Produce json
// @Param kind query string true "container / network / volume"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/infra_clean [get]
func (h *Handler) InfraClean(c *gin.Context) {
	kind := c.Query("kind")
	if !isCleanKind(kind) {
		response.BadRequest(c, "kind 参数不合法")
		return
	}
	rows, err := h.svc.ListCleanInfra(kind)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "查询可清理资源失败")
		return
	}
	response.OK(c, rows)
}

// InfraCleanRequest 批量清理请求体。
type InfraCleanRequest struct {
	Kind string   `json:"kind"` // container / network / volume
	IDs  []string `json:"ids"`  // 待删除标识：容器/网络为 ID，卷为名称
}

// InfraCleanSubmit 批量清理网络 / 卷。
//
// @Summary 批量清理资源
// @Description 按标识列表批量删除停止的容器 / 未使用的网络或卷（容器不带 force，运行中会被引擎拒绝）
// @Tags docker
// @Accept json
// @Produce json
// @Param body body InfraCleanRequest true "清理类型与标识列表"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/docker/infra_clean [post]
func (h *Handler) InfraCleanSubmit(c *gin.Context) {
	var p InfraCleanRequest
	if err := c.ShouldBindJSON(&p); err != nil {
		response.BadRequest(c, "请求参数不合法")
		return
	}
	if !isCleanKind(p.Kind) {
		response.BadRequest(c, "kind 参数不合法")
		return
	}
	if len(p.IDs) == 0 {
		response.BadRequest(c, "请选择要清理的资源")
		return
	}
	res, err := h.svc.CleanInfra(p.Kind, p.IDs)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, "清理失败")
		return
	}
	response.OK(c, res)
}

// isCleanKind 校验清理对象类型。
func isCleanKind(kind string) bool {
	switch kind {
	case dockersvc.CleanKindContainer, dockersvc.CleanKindNetwork, dockersvc.CleanKindVolume:
		return true
	}
	return false
}
