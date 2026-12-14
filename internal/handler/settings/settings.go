// Package settings 系统设置域 gin 路由处理。
//
// 路由挂在 /manager/settings（需登录），当前提供以下设置组：
//   - 访问地址：GET /access、POST /access（已安装应用端口跳转的 URL 拼接）
//   - 自定义 DNS：GET /dns、POST /dns、POST /dns/revert、POST /dns/test
//   - 主机 hosts：GET /hosts、POST /hosts（/etc/hosts 解析记录管理，见 hosts.go）
//   - 主机名 / 时区 / 时间同步：见 system.go
//   - 登录背景：见 login_bg.go（配置 / 上传图片 / 清除）
//   - 镜像导出：见 image_export.go（导出 tar 的保存目录与保留时长）
//   - 镜像站：见 image_mirror.go（面板拉取镜像时的自定义镜像站）
//   - 容器引擎：见 container_engine.go（Docker / Kiri 端点切换）
//   - 商店设置：见 store_settings.go（安装端口默认值 / 版本列表展示数量）
//   - 代理地址：见 proxy.go（面板对外请求统一走代理，见 internal/pkg/httpx）
//   - 运行日志：见 log_export.go（目录现状 + 一键导出 ZIP）
package settings

import (
	"github.com/gin-gonic/gin"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	"cnb.cool/liuyi178/library/response"
	settingssvc "cnb.cool/liumou178/GoPanel/internal/service/settings"
)

// Handler 系统设置路由处理器。
type Handler struct{}

// New 创建系统设置处理器。
func New() *Handler { return &Handler{} }

// Register 注册路由（需登录）。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`/access`, h.AccessGet)
	g.POST(`/access`, h.AccessSave)
	g.GET(`/dns`, h.DnsState)
	g.POST(`/dns`, h.DnsSaveAndApply)
	g.POST(`/dns/revert`, h.DnsRevert)
	g.POST(`/dns/test`, h.DnsTest)
	g.GET(`/image_export`, h.ImageExportGet)
	g.POST(`/image_export`, h.ImageExportSave)
	g.GET(`/image_mirror`, h.ImageMirrorGet)
	g.POST(`/image_mirror`, h.ImageMirrorSave)
	g.GET(`/container_engine`, h.ContainerEngineGet)
	g.POST(`/container_engine`, h.ContainerEngineSave)
	g.POST(`/container_engine/probe`, h.ContainerEngineProbe)
	g.GET(`/container_engine/users`, h.ContainerEngineUsers)
	g.POST(`/container_engine/user_engines`, h.ContainerEngineUserAdd)
	g.DELETE(`/container_engine/user_engines`, h.ContainerEngineUserRemove)
	g.POST(`/container_engine/remote_engines`, h.ContainerEngineRemoteAdd)
	g.DELETE(`/container_engine/remote_engines`, h.ContainerEngineRemoteRemove)
	g.GET(`/store`, h.StoreSettingsGet)
	g.POST(`/store`, h.StoreSettingsSave)
	g.GET(`/github_accel`, h.GithubAccelGet)
	g.POST(`/github_accel`, h.GithubAccelSave)
	g.POST(`/github_accel/probe`, h.GithubAccelProbe)
	g.GET(`/github_accel/sites`, h.GithubSiteList)
	g.POST(`/github_accel/sites`, h.GithubSiteCreate)
	g.PUT(`/github_accel/sites/:uuid`, h.GithubSiteUpdate)
	g.DELETE(`/github_accel/sites/:uuid`, h.GithubSiteDelete)
	g.POST(`/github_accel/sites/:uuid/check`, h.GithubSiteCheck)
	g.POST(`/github_accel/check_all`, h.GithubSiteCheckAll)
	g.GET(`/proxy`, h.ProxyGet)
	g.POST(`/proxy`, h.ProxySave)
	g.POST(`/proxy/test`, h.ProxyTest)
	h.registerHosts(g)
	h.registerTls(g)
	h.registerSystem(g)
	h.registerLoginBg(g)
	h.registerTransfer(g)
	h.registerLogExport(g)
}

// DnsState 查询自定义 DNS 配置与生效状态。
//
// @Summary 自定义 DNS 配置查询
// @Description 返回已保存配置、是否已应用、当前生效 nameserver 与路径提示
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/dns [get]
func (h *Handler) DnsState(c *gin.Context) {
	response.Success(c, "操作成功", settingssvc.DnsState())
}

// DnsSaveAndApply 保存自定义 DNS 配置并立即应用到系统。
//
// @Summary 保存并应用自定义 DNS
// @Description 启用时写入 /etc/resolv.conf（保留原配置可恢复）；关闭时恢复系统默认
// @Tags settings
// @Produce json
// @Param body body settingsdata.SaveRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/dns [post]
func (h *Handler) DnsSaveAndApply(c *gin.Context) {
	req := &settingsdata.SaveRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	state, err := settingssvc.DnsSaveAndApply(req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", state)
}

// DnsRevert 恢复系统默认 DNS（还原 resolv.conf 并关闭自定义）。
//
// @Summary 恢复系统默认 DNS
// @Description 移除自定义 DNS 块、还原被注释的原 nameserver，并将配置置为关闭
// @Tags settings
// @Produce json
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/dns/revert [post]
func (h *Handler) DnsRevert(c *gin.Context) {
	state, err := settingssvc.DnsRevert()
	if err != nil {
		response.ServerError(c, err.Error())
		return
	}
	response.Success(c, "操作成功", state)
}

// DnsTest 连通性检测：对给定服务器执行真实 DNS 查询。
//
// @Summary 自定义 DNS 连通性检测
// @Description 对每个待测 IPv4 服务器发起 A 记录查询，返回耗时与解析结果
// @Tags settings
// @Produce json
// @Param body body settingsdata.TestRequest true "请求体"
// @Success 200 {object} response.Response "操作成功"
// @Router /manager/settings/dns/test [post]
func (h *Handler) DnsTest(c *gin.Context) {
	req := &settingsdata.TestRequest{}
	if err := c.ShouldBindJSON(req); err != nil {
		_ = c.Error(err)
		response.BadRequest(c, `参数错误：`+err.Error())
		return
	}
	result, err := settingssvc.DnsCheckServers(req.Servers, req.Domain)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, "操作成功", result)
}
