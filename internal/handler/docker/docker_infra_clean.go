// 网络 / 卷清理接口。
package docker

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liumou.site/GoPanel/internal/response"
	dockersvc "cnb.cool/liumou.site/GoPanel/internal/service/docker"
)

// InfraClean 未使用网络 / 卷候选查询。
//
// @Summary 网络卷清理候选
// @Description 返回未被容器使用的网络或卷（kind 为 network / volume）
// @Tags docker
// @Produce json
// @Param kind query string true "network 或 volume"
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
		c.Error(err)
		response.ServerError(c, "查询可清理资源失败")
		return
	}
	response.OK(c, rows)
}

// InfraCleanRequest 网络 / 卷批量清理请求体。
type InfraCleanRequest struct {
	Kind string   `json:"kind"` // network 或 volume
	IDs  []string `json:"ids"`  // 待删除标识：网络为 ID，卷为名称
}

// InfraCleanSubmit 批量清理网络 / 卷。
//
// @Summary 批量清理网络卷
// @Description 按标识列表批量删除未使用的网络或卷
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
		c.Error(err)
		response.ServerError(c, "清理失败")
		return
	}
	response.OK(c, res)
}

// isCleanKind 校验清理对象类型。
func isCleanKind(kind string) bool {
	return kind == dockersvc.CleanKindNetwork || kind == dockersvc.CleanKindVolume
}
