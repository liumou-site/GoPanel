// dnsaccount_conn.go DNS 账号连接状态域路由处理（检测 / 定时设置）。
package dnsaccount

import (
	"errors"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/handler/params"
	"cnb.cool/liuyi178/library/response"
	"cnb.cool/liumou178/GoPanel/internal/service/dnsaccount"
)

// CheckOne 检测单个账号连接并回写状态。
//
// @Summary 检测 DNS 账号连接
// @Description 对指定账号发起一次只读探测，结果回写连接状态供列表展示
// @Tags dnsaccount
// @Produce json
// @Param id path int true "账号ID"
// @Success 200 {object} response.Response "操作成功"
// @Failure 404 {object} response.Response "账号不存在"
// @Router /dnsaccount/conn/check/{id} [post]
func (h *Handler) CheckOne(c *gin.Context) {
	uuid, ok := params.Uuid(c, "id")
	if !ok {
		return
	}
	res, err := h.svc.CheckOne(c.Request.Context(), uuid)
	if err != nil {
		if errors.Is(err, dnsaccount.ErrNotFound) {
			response.NotFound(c, dnsAccountError(err))
			return
		}
		response.ServerError(c, "检测 DNS 账号连接失败: "+dnsAccountError(err))
		return
	}
	response.Success(c, "操作成功", res)
}

// CheckAll 检测全部账号连接并回写状态。
//
// @Summary 检测全部 DNS 账号连接
// @Description 逐个检测全部账号的连通性，结果批量回写连接状态
// @Tags dnsaccount
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount/conn/check [post]
func (h *Handler) CheckAll(c *gin.Context) {
	res, err := h.svc.CheckAll(c.Request.Context())
	if err != nil {
		response.ServerError(c, "检测 DNS 账号连接失败: "+dnsAccountError(err))
		return
	}
	response.Success(c, "操作成功", res)
}

// ConnSettings 读取连接检测设置。
//
// @Summary DNS 账号连接检测设置
// @Description 返回后台定时检测的开关与周期
// @Tags dnsaccount
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /dnsaccount/conn/settings [get]
func (h *Handler) ConnSettings(c *gin.Context) {
	response.Success(c, "操作成功", dnsaccount.ConnCheckSettingsGet())
}

// ConnSettingsSave 保存连接检测设置。
//
// @Summary 保存 DNS 账号连接检测设置
// @Description 更新后台定时检测的开关与周期（周期 5~1440 分钟）
// @Tags dnsaccount
// @Accept json
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /dnsaccount/conn/settings [put]
func (h *Handler) ConnSettingsSave(c *gin.Context) {
	in := &dnsaccount.ConnCheckSettings{}
	if err := c.ShouldBindJSON(in); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	settings, err := dnsaccount.ConnCheckSettingsUpdate(in)
	if err != nil {
		response.ServerError(c, "保存连接检测设置失败: "+dnsAccountError(err))
		return
	}
	response.Success(c, "操作成功", settings)
}
