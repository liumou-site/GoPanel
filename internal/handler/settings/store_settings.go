// store_settings.go 系统设置「商店设置」读写路由（/manager/settings/store）。
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liumou178/GoPanel/internal/response"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
)

// StoreSettingsGet 查询商店设置。
//
// @Summary 商店设置查询
// @Description 返回安装端口默认值（创建上游 / 创建后端节点 / 放开防火墙）与应用版本列表最多展示的 tag 数（默认 3，最大 10）
// @Tags settings
// @Produce json
// @Success 200 {object} response.Body{data=settingsdata.StoreSettings} "操作成功"
// @Router /manager/settings/store [get]
func (h *Handler) StoreSettingsGet(c *gin.Context) {
	response.OK(c, settingssvc.StoreSettingsGet())
}

// StoreSettingsSave 保存商店设置。
//
// @Summary 保存商店设置
// @Description 保存安装端口默认值（上游、后端节点、防火墙）与应用版本列表展示数量；数量超过 10 收敛到 10，非正数回退默认 3
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.SaveStoreSettingsRequest true "请求体"
// @Success 200 {object} response.Body{data=settingsdata.StoreSettings} "操作成功"
// @Failure 400 {object} response.Body "参数错误"
// @Router /manager/settings/store [post]
func (h *Handler) StoreSettingsSave(c *gin.Context) {
	req := &settingsdata.SaveStoreSettingsRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := settingssvc.StoreSettingsSave(req)
	if err != nil {
		_ = c.Error(err)
		response.ServerError(c, `保存商店设置失败`)
		return
	}
	response.OK(c, cfg)
}
