package desktop

import (
	"github.com/gin-gonic/gin"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
	"cnb.cool/liuyi178/library/response"
)

// Config 读取 [desktop] 连接参数（采集地址 / guacd 地址 / 自动拉起等）。
//
// @Summary 读取远程桌面连接参数
// @Description 返回当前生效的采集地址、guacd 地址、guacd 视角采集地址与自动拉起开关；口令只返回是否已设置
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response{data=desktopdata.ConfigView} "操作成功"
// @Router /desktop/config [get]
func (h *Handler) Config(c *gin.Context) {
	response.Success(c, "操作成功", desktopsvc.CurrentConfig())
}

// SaveConfig 保存 [desktop] 连接参数并热应用。
//
// @Summary 保存远程桌面连接参数
// @Description 校验并写入 config.toml 的 [desktop] 段，随后热加载；采集地址变化会回收旧 x11vnc，下一次连接按新端口重新拉起
// @Tags desktop
// @Accept json
// @Produce json
// @Param body body desktopdata.ConfigUpdate true "连接参数"
// @Success 200 {object} response.Response{data=desktopdata.ConfigView} "操作成功"
// @Router /desktop/config [post]
func (h *Handler) SaveConfig(c *gin.Context) {
	var req desktopdata.ConfigUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorResponse(c, 400, `请求参数解析失败: `+err.Error())
		return
	}
	view, err := desktopsvc.SaveConfig(req)
	if err != nil {
		response.ErrorResponse(c, 400, err.Error())
		return
	}
	response.Success(c, "操作成功", view)
}

// ResetVNCPassword 重置 VNC 口令为随机值并重启 x11vnc。
//
// @Summary 重置 VNC 口令
// @Description 生成新的随机 VNC 口令并重启 x11vnc，清除 config.toml 中的自定义口令
// @Tags desktop
// @Produce json
// @Success 200 {object} response.Response{data=desktopdata.ConfigView} "操作成功"
// @Router /desktop/reset-vnc-password [post]
func (h *Handler) ResetVNCPassword(c *gin.Context) {
	if err := desktopsvc.ResetVNCPassword(); err != nil {
		response.ErrorResponse(c, 400, err.Error())
		return
	}
	response.Success(c, "操作成功", desktopsvc.CurrentConfig())
}
