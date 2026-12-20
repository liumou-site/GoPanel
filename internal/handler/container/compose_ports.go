// 编排项目访问端口查询接口。
package container

import (
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liuyi178/library/response"
)

// ComposePorts 查询编排项目宿主机映射端口的访问链接。
//
// @Summary 编排项目访问端口
// @Description 解析 compose YAML（含同目录 .env 插值）中映射到宿主机的 TCP 端口，返回可跳转的 http/https 端口；
// @Description 只写容器端口（宿主端口随机分配）与 UDP 不返回
// @Tags container
// @Produce json
// @Param project query string true "编排项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_ports [get]
func (h *Handler) ComposePorts(c *gin.Context) {
	project := c.Query("project")
	if strings.Compare(project, ``) == 0 {
		response.BadRequest(c, "项目名不能为空")
		return
	}
	rows, err := h.svc.ComposeAccessPortsAt(project, c.Query(`endpoint`))
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "查询编排访问端口失败", err)
		return
	}
	response.Success(c, "操作成功", rows)
}
