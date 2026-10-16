// access.go 系统设置「访问地址」组：查询与保存。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/settings"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/response"
	settingssvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/settings"
)

// AccessGet 查询访问地址配置。
//
// @Summary 访问地址配置查询
// @Description 返回已保存的访问地址（用于已安装应用端口点击跳转的 URL 拼接）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/access [get]
func (h *Handler) AccessGet(c *gin.Context) {
	response.OK(c, settingssvc.AccessGet())
}

// AccessSave 保存访问地址（留空表示清除）。
//
// @Summary 保存访问地址
// @Description 保存面板访问地址（协议 + 主机[:端口]，不允许带路径），留空表示清除
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveAccessRequest true "请求体"
// @Success 200 {object} response.Body "操作成功"
// @Router /manager/settings/access [post]
func (h *Handler) AccessSave(c *gin.Context) {
	req := &settingsdata.SaveAccessRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	if err := settingssvc.AccessSave(req.Address); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, settingssvc.AccessGet())
}
