// auto.go 升级「闲时自动更新」设置读写路由（/upgrade/auto）。
//
// 设置内容：启用开关 + 检测时间窗（默认 00:00-06:00，终点早于起点表示
// 跨午夜窗口）。更新通道沿用全局通道接口（GET/POST /upgrade/channel），
// 此处不重复提供。保存成功后唤醒闲时调度器立即按新配置执行一轮
// （未启用 / 不在窗口时该轮会直接跳过）。
package upgrade

import (
	"github.com/gin-gonic/gin"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	"cnb.cool/liuyi178/library/response"
)

// AutoSettingsGet 查询闲时自动更新设置。
//
// @Summary 闲时自动更新设置查询
// @Description 返回启用开关与检测时间窗（默认 00:00-06:00，窗口终点早于起点表示跨午夜）；更新通道走 /upgrade/channel
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response{data=upgradedata.UpgradeAutoSettings} "操作成功"
// @Router /upgrade/auto [get]
func (h *Handler) AutoSettingsGet(c *gin.Context) {
	response.Success(c, "操作成功", upgrade.UpgradeAutoSettingsGet())
}

// AutoSettingsSave 保存闲时自动更新设置。
//
// @Summary 保存闲时自动更新设置
// @Description 启用后，检测窗口内发现新版本会自动下载升级包并替换重启（默认窗口 00:00-06:00）；非法时间格式回退默认值；保存后立即按新配置执行一轮检测
// @Tags upgrade
// @Accept json
// @Produce json
// @Param body body upgradedata.SaveUpgradeAutoSettingsRequest true "请求体"
// @Success 200 {object} response.Response{data=upgradedata.UpgradeAutoSettings} "操作成功"
// @Failure 400 {object} response.Response "参数错误"
// @Router /upgrade/auto [post]
func (h *Handler) AutoSettingsSave(c *gin.Context) {
	req := &upgradedata.SaveUpgradeAutoSettingsRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	cfg, err := upgrade.UpgradeAutoSettingsSave(req)
	if err != nil {
		_ = c.Error(err)
		httperr.Failure(c, "保存闲时自动更新设置失败", err)
		return
	}
	// 保存即生效：唤醒调度器按新开关 / 窗口立即执行一轮
	upgrade.GlobalAutoApplyScheduler.Wake()
	response.Success(c, "操作成功", cfg)
}
