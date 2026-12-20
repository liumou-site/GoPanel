// compose_env_handlers.go 编排项目 .env 环境变量读写接口（从 compose_handlers.go 拆出）。
package container

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
)

// ComposeEnv 编排项目 .env 环境变量（项目级，来自 compose 文件同目录的 .env）。
//
// @Summary 编排项目环境变量
// @Description 读取编排项目 compose 文件同目录下的 .env 文件内容（KEY=VALUE 文本）
// @Tags container
// @Produce json
// @Param name query string true "项目名"
// @Param endpoint query string false "项目所属引擎端点（留空=默认引擎）"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_env [get]
func (h *Handler) ComposeEnv(c *gin.Context) {
	name := c.Query("name")
	if strings.Compare(name, ``) == 0 {
		response.BadRequest(c, "name 参数不能为空")
		return
	}
	view, err := h.svc.ComposeEnvAt(name, c.Query(`endpoint`))
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}

// ComposeEnvSave 保存编排项目的 .env 环境变量文件（KEY=VALUE 文本）。
//
// @Summary 保存编排项目环境变量
// @Description 将编辑后的文本写回 compose 文件同目录下的 .env（# 注释原样保留）
// @Tags container
// @Produce json
// @Param body body ComposeEnvSaveRequest true "项目名与文本内容"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/container/compose_env [put]
func (h *Handler) ComposeEnvSave(c *gin.Context) {
	var req ComposeEnvSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.SaveComposeEnvAt(req.Name, req.Content, req.Endpoint)
	if err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", view)
}
