// capabilities.go 容器引擎能力矩阵接口。
package container

import (
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// EngineCapabilities 返回当前或指定引擎的能力矩阵。
//
// @Summary 引擎能力矩阵
// @Description 按引擎类型与运行事实返回可用功能、不可用原因与版本/存储/cgroup 信息
// @Tags container
// @Produce json
// @Param endpoint query string false "引擎端点，留空为当前默认引擎"
// @Param engine query string false "引擎类型；endpoint 为空时按类型选择可用引擎"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/engine_capabilities [get]
func (h *Handler) EngineCapabilities(c *gin.Context) {
	caps, err := h.svc.EngineCapabilities(c.Query("engine"), c.Query("endpoint"))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", caps)
}
