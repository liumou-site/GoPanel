// bastion_watermark.go 终端水印设置路由。
package bastion

import (
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/bastion"
	"cnb.cool/liuyi178/library/response"
)

// registerWatermarkRoutes 注册水印路由（由 Register 调用）。
func (h *Handler) registerWatermarkRoutes(g *gin.RouterGroup) {
	g.GET(`watermark`, h.WatermarkGet)
	g.PUT(`watermark`, h.WatermarkSave)
}

// WatermarkGet 终端水印设置。
//
// @Summary 终端水印设置
// @Description 返回水印开关、文本模板（占位符 {user}/{host}/{ip}/{time}）与样式
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/watermark [get]
func (h *Handler) WatermarkGet(c *gin.Context) {
	m, err := bastion.WatermarkGet()
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "读取水印设置失败", err)
		return
	}
	response.Success(c, "操作成功", m)
}

// WatermarkSave 保存终端水印设置。
//
// @Summary 保存终端水印设置
// @Description 参数越界（不透明度 5-60、字号 10-32）自动回落默认值
// @Tags bastion
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /bastion/watermark [put]
func (h *Handler) WatermarkSave(c *gin.Context) {
	in := &bastiondata.WatermarkRequest{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误`)
		return
	}
	m, err := bastion.WatermarkSave(in)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "保存水印设置失败", err)
		return
	}
	response.Success(c, "操作成功", m)
}
