// dnsaccount_test.go DNS 账号「测试连接」路由处理。
package dnsaccount

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/dnsaccount"
)

// Test 测试 DNS 账号连接。
//
// @Summary 测试 DNS 账号连接
// @Description 校验 DNS 服务商凭据连通性（表单未保存凭据可直接测试；指定 ID 且凭据留空时沿用已保存的值）
// @Tags dnsaccount
// @Accept json
// @Produce json
// @Param body body dnsaccount.TestInput true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Failure 404 {object} response.Body "账号不存在"
// @Router /dnsaccount/test [post]
func (h *Handler) Test(c *gin.Context) {
	in := &dnsaccount.TestInput{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	res, err := h.svc.Test(c.Request.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, dnsaccount.ErrNotFound):
			response.NotFound(c, dnsAccountError(err))
		case errors.Is(err, dnsaccount.ErrInvalidInput),
			errors.Is(err, dnsaccount.ErrCredentialMissing):
			response.BadRequest(c, dnsAccountError(err))
		default:
			response.ServerError(c, "测试连接失败: "+dnsAccountError(err))
		}
		return
	}
	response.OK(c, res)
}
