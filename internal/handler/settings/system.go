// system.go 系统设置域：主机名 / 时区 / 时间同步的 gin 路由处理。
//
// 部署形态：二进制宿主机安装，直接操作本机（hostnamectl / timedatectl /
// /etc/hostname、/etc/localtime）；时间同步用内置 SNTP 客户端查询 NTP 服务器
// （默认 ntp.aliyun.com，可自定义）后校准系统时钟。
package settings

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
	"cnb.cool/liuyi178/library/response"
)

// registerSystem 注册系统级设置端点（hostname / timezone / time_sync）。
func (h *Handler) registerSystem(g *gin.RouterGroup) {
	g.GET(`/hostname`, h.HostnameGet)
	g.POST(`/hostname`, h.HostnameSave)
	g.GET(`/timezone`, h.TimezoneGet)
	g.GET(`/timezone/list`, h.TimezoneListGet)
	g.POST(`/timezone`, h.TimezoneSave)
	g.GET(`/time_sync`, h.TimeSyncGet)
	g.POST(`/time_sync`, h.TimeSyncApply)
	g.POST(`/time_sync/test`, h.TimeSyncTest)
}

// HostnameGet 查询主机名。
//
// @Summary 主机名查询
// @Description 返回静态主机名（/etc/hostname）、内核瞬态名、pretty 名与一致性状态
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/hostname [get]
func (h *Handler) HostnameGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.HostnameGet())
}

// HostnameSave 修改主机名。
//
// @Summary 修改主机名
// @Description 优先 hostnamectl（无 systemd 回退 /etc/hostname + hostname）；/etc/hosts 中 127.0.1.1 段旧名同步替换（带备份）
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.HostnameRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "主机名不合法或写入失败"
// @Router /manager/settings/hostname [post]
func (h *Handler) HostnameSave(c *gin.Context) {
	req := &settingsdata.HostnameRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	info, err := settingssvc.HostnameSet(req.Hostname)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// TimezoneGet 查询时区。
//
// @Summary 时区查询
// @Description 返回当前时区（IANA 名称）与 /etc/localtime 指向是否一致
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/timezone [get]
func (h *Handler) TimezoneGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.TimezoneGet())
}

// TimezoneListGet 枚举可用时区。
//
// @Summary 可用时区列表
// @Description 枚举 zoneinfo 下全部可用时区（IANA 名称），Asia/Shanghai 置顶、UTC 次之，供前端下拉模糊搜索
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/timezone/list [get]
func (h *Handler) TimezoneListGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.TimezoneList())
}

// TimezoneSave 修改时区。
//
// @Summary 修改时区
// @Description 时区须为 zoneinfo 中真实存在的 IANA 名称；优先 timedatectl，无 systemd 回退重定向 /etc/localtime
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.TimezoneRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "时区不合法或设置失败"
// @Router /manager/settings/timezone [post]
func (h *Handler) TimezoneSave(c *gin.Context) {
	req := &settingsdata.TimezoneRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	info, err := settingssvc.TimezoneSet(req.Timezone)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", info)
}

// TimeSyncGet 查询时间与同步状态。
//
// @Summary 时间与同步状态查询
// @Description 返回本机时间、UTC 时间、时区、系统 NTP 同步状态与已保存的 NTP 服务器及最近同步记录
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/time_sync [get]
func (h *Handler) TimeSyncGet(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.TimeSyncGetState())
}

// TimeSyncApply 手动同步时间。
//
// @Summary 手动同步时间
// @Description 内置 SNTP 客户端查询 NTP 服务器（默认 ntp.aliyun.com，可自定义）后校准系统时钟；请求带 servers 时同时保存为新配置
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.TimeSyncRequest false "NTP 服务器列表"
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "参数不合法或同步失败"
// @Router /manager/settings/time_sync [post]
func (h *Handler) TimeSyncApply(c *gin.Context) {
	req := &settingsdata.TimeSyncRequest{}
	_ = c.ShouldBindJSON(req) // 空请求体 = 沿用已保存配置
	state, err := settingssvc.TimeSyncApply(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", state)
}

// TimeSyncTest NTP 连通性测试（创建后台任务）。
//
// @Summary NTP 服务器连通性测试
// @Description 创建后台测试任务并立即返回 task_id；任务对指定 NTP 服务器发起 SNTP 查询，返回时钟偏移与往返耗时（不改系统时间），结果见任务摘要与日志
// @Tags settings
// @Accept json
// @Produce json
// @Param body body settingsdata.TimeSyncTestRequest true "请求体"
// @Success 200 {object} response.Response{data=settingsdata.TimeSyncTestTaskResponse} "操作成功（返回 task_id）"
// @Failure 400 {object} response.Response "服务器地址不合法"
// @Failure 409 {object} response.Response "该服务器已有正在执行的测试任务"
// @Router /manager/settings/time_sync/test [post]
func (h *Handler) TimeSyncTest(c *gin.Context) {
	req := &settingsdata.TimeSyncTestRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	taskID, err := settingssvc.TimeSyncTestTask(strings.TrimSpace(req.Server))
	switch {
	case err == nil && strings.Compare(taskID, ``) != 0:
		response.Success(c, "操作成功", settingsdata.TimeSyncTestTaskResponse{TaskID: taskID})
	case err == nil:
		httperr.Failure(c, "创建 NTP 测试任务失败", err)
	case errors.Is(err, tasksvc.ErrTaskRunning):
		response.Conflict(c, err.Error())
	default:
		response.BadRequest(c, err.Error())
	}
}
