// systemcheck_config.go 体检问题的配置接口：journald 日志体积上限。
//
// 体检页的「去配置」按钮直接调用这里读写并生效，不再跳别的页面。
// 读写都只作用于面板所在宿主机（明细表只展示本机结论）；agent 链不挂这些
// 路由，远程节点的体检结论只作展示，不提供跨节点配置。
package systemcheck

import (
	"github.com/gin-gonic/gin"

	"cnb.cool/liuyi178/library/response"
	hostconfigsvc "cnb.cool/liumou178/GoPanel/internal/service/hostconfig"
)

// JournalConfigGet journald 日志上限的当前生效配置与占用。
//
// @Summary 读取 journald 日志上限配置
// @Description 返回当前生效的 SystemMaxUse / SystemKeepFree（含来源文件）、是否面板托管与日志目录占用，供体检页「去配置」弹窗预填
// @Tags system
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /system/check/config/journal [get]
func (h *Handler) JournalConfigGet(c *gin.Context) {
	response.Success(c, "操作成功", hostconfigsvc.JournalConfigGet())
}

// journalConfigSaveRequest 保存 journald 上限的入参。
type journalConfigSaveRequest struct {
	SystemMaxUse   string `json:"system_max_use"`   // 日志上限（如 1G / 512M / infinity）；必填
	SystemKeepFree string `json:"system_keep_free"` // 磁盘最小保留空间（如 1G）；空 = 不配置
	Vacuum         bool   `json:"vacuum"`           // 保存后立即按新上限清理历史日志
}

// JournalConfigSave 保存 journald 上限并生效（写 drop-in + 可选清理 + 重启）。
//
// @Summary 保存 journald 日志上限配置
// @Description 写入 /etc/systemd/journald.conf.d/gopanel.conf（drop-in，不改发行版主配置），可选先按新上限清理历史日志（journalctl --vacuum-size），再重启 systemd-journald 生效；非 systemd 宿主或非法容量值会被拒绝
// @Tags system
// @Accept json
// @Produce json
// @Param body body journalConfigSaveRequest true "上限配置（system_max_use 必填，如 1G / infinity）"
// @Success 200 {object} response.Response "操作成功（已生效）"
// @Failure 400 {object} response.Response "参数不合法 / 非 systemd 宿主"
// @Router /system/check/config/journal [post]
func (h *Handler) JournalConfigSave(c *gin.Context) {
	var req journalConfigSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, `请求参数不合法`)
		return
	}
	if err := hostconfigsvc.JournalSave(hostconfigsvc.JournalSaveInput{
		SystemMaxUse:   req.SystemMaxUse,
		SystemKeepFree: req.SystemKeepFree,
		Vacuum:         req.Vacuum,
	}); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", nil)
}
