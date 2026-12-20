// Package upgrade 自动更新检查域 gin 路由处理。
//
// 迁移自 backend/handler/upgrade.go：REST 风格，
// 语义与旧接口一一对应（检查/忽略/取消忽略/下载/进度/关于/重启）。
package upgrade

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httperr"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	"github.com/gin-gonic/gin"

	"cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	"cnb.cool/liuyi178/library/response"
)

// Handler 升级域路由处理器。
type Handler struct {
	svc *upgrade.Service // 升级业务服务（版本检查/下载/上传/进度/重启）
}

// New 创建升级处理器。
func New(svc *upgrade.Service) *Handler {
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`check`, h.Check)
	g.GET(`preview`, h.Preview)
	g.GET(`last-check`, h.LastCheck)
	g.GET(`auto`, h.AutoSettingsGet)
	g.POST(`auto`, h.AutoSettingsSave)
	g.GET(`records`, h.Records)
	g.GET(`channel`, h.Channel)
	g.POST(`channel`, h.SetChannel)
	g.POST(`ignore`, h.Ignore)
	g.POST(`unignore`, h.Unignore)
	g.POST(`download`, h.Download)
	g.POST(`upload`, h.Upload)
	g.GET(`progress`, h.Progress)
	g.GET(`rollback`, h.RollbackStatus)
	g.POST(`rollback`, h.Rollback)
	g.GET(`about`, h.About)
	g.POST(`restart`, h.Restart)
	g.POST(`service_restart`, h.ServiceRestart)
}

// Check 检测是否有新版本可用。
//
// @Summary 检查更新
// @Description 检查是否有新版本可用（返回当前版本、最新版本与更新说明）
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/check [get]
func (h *Handler) Check(c *gin.Context) {
	info := h.svc.Check()
	// 检查结果接入站内通知：发现新版本 / 新构建时推送（与自动检查共用去重标记）
	h.svc.NotifyCheck(info)
	response.Success(c, "操作成功", info)
}

// Preview 升级预览：目标 tag 的发布内容、新旧版本对比与落盘分区空间。
//
// @Summary 升级预览
// @Description 一键更新前的确认步骤：返回检查结果、新旧版本对比（版本/发布标签/构建时间/发布时间/提交/体积）与升级包落盘分区的剩余空间；相比 /upgrade/check 会额外探测升级包体积并读磁盘，仅供打开升级弹窗时调用
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/preview [get]
func (h *Handler) Preview(c *gin.Context) {
	preview := h.svc.Preview()
	// 预览同样是一次「用户主动检查」，与 Check 共用去重后的站内通知
	h.svc.NotifyCheck(preview.Info)
	response.Success(c, "操作成功", preview)
}

// Ignore 忽略指定版本。
//
// @Summary 忽略指定版本
// @Description 忽略指定版本的更新提醒
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/ignore [post]
func (h *Handler) Ignore(c *gin.Context) {
	var req struct {
		Version string `json:"version"` // 忽略的版本号
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, "参数错误")
		return
	}
	version := strings.TrimSpace(req.Version)
	if strings.Compare(version, ``) == 0 {
		response.BadRequest(c, "版本号不能为空")
		return
	}
	if err := h.svc.IgnoreVersion(version); err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", upgradedata.IgnoreResponse{Version: version, Ignored: h.svc.IgnoredVersions()})
}

// Unignore 取消忽略指定版本（留空清空全部）。
//
// @Summary 取消忽略版本
// @Description 取消对指定版本的忽略
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/unignore [post]
func (h *Handler) Unignore(c *gin.Context) {
	var req struct {
		Version string `json:"version"` // 取消忽略的版本号
	}
	_ = c.ShouldBindJSON(&req)
	version := strings.TrimSpace(req.Version)
	if err := h.svc.ClearIgnoreVersion(version); err != nil {
		httperr.Internal(c, err)
		return
	}
	response.Success(c, "操作成功", upgradedata.IgnoreResponse{Version: version, Ignored: h.svc.IgnoredVersions()})
}

// Download 下载升级包到面板配置目录（异步入盘，重启后自动替换）。
//
// @Summary 下载更新包
// @Description 下载指定版本的更新包（异步，可通过进度接口查询）
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/download [post]
func (h *Handler) Download(c *gin.Context) {
	var req struct {
		URL string `json:"url"` // 手工指定的升级包下载地址
	}
	_ = c.ShouldBindJSON(&req)
	url := strings.TrimSpace(req.URL)
	if strings.Compare(url, ``) == 0 {
		info := h.svc.Check()
		if !info.HasUpdate || strings.Compare(info.DownloadURL, ``) == 0 {
			response.BadRequest(c, "没有可下载的新版本（"+info.Message+"）")
			return
		}
		url = info.DownloadURL
	}
	if err := h.svc.DownloadLatest(url); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", upgradedata.DownloadResponse{URL: url})
}

// RollbackStatus 回滚可用性状态。
//
// @Summary 回滚状态
// @Description 返回是否存在可回滚的历史版本备份及当前环境是否支持回滚
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/rollback [get]
func (h *Handler) RollbackStatus(c *gin.Context) {
	response.Success(c, "操作成功", h.svc.RollbackStatus())
}

// Rollback 回滚到上一版本。
//
// @Summary 回滚到上一版本
// @Description 把当前程序与升级备份互换（可反复执行切回），移除待替换升级包并原地重启；仅 Linux 二进制部署支持
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Failure 400 {object} response.Response "无备份 / 环境不支持"
// @Router /upgrade/rollback [post]
func (h *Handler) Rollback(c *gin.Context) {
	if err := h.svc.Rollback(); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// 延迟到响应写出后再重启，避免请求方拿到连接错误
	go func() {
		time.Sleep(1200 * time.Millisecond)
		_ = upgrade.RestartProcess()
	}()
	response.Success(c, "操作成功", upgradedata.RestartResponse{
		Restart:  true,
		Message:  "回滚完成，面板即将重启并运行备份版本（页面数据可能短暂不可用）",
		LoginURL: safeEntryLoginURL(),
	})
}

// Progress 升级任务状态。
//
// @Summary 下载进度
// @Description 查询更新包下载进度
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /upgrade/progress [get]
func (h *Handler) Progress(c *gin.Context) {
	response.Success(c, "操作成功", upgradedata.ProgressResponse{
		Progress:    h.svc.Progress(),
		HasPending:  h.svc.HasPending(),
		PendingPath: h.svc.PendingPath(),
	})
}

// LastCheck 最近一次自动检查更新的缓存结果（不打发布服务器）。
//
// @Summary 最近自动检查结果
// @Description 返回后台定时检查的缓存结果与检查时间（info 为 null 表示尚未执行过自动检查）；实时检测仍走 /upgrade/check
// @Tags upgrade
// @Produce json
// @Success 200 {object} response.Response "查询成功"
// @Router /upgrade/last-check [get]
func (h *Handler) LastCheck(c *gin.Context) {
	info, checkedAt := h.svc.LastCheck()
	response.Success(c, "操作成功", upgradedata.LastCheckResponse{Info: info, CheckedAt: checkedAt})
}

// 升级包上传 / 程序信息 / 重启见 upgrade_package.go。
