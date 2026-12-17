// Package container 容器管理域 gin 路由处理。
//
// 契约对齐前端 frontend/management/src/api/container.ts：
//
//	GET  /manager/container/info             系统信息（只读内存缓存）
//	POST /manager/container/info/refresh     显式刷新概览（同步采集一次）
//	GET  /manager/container/containers       容器列表
//	GET  /manager/container/container_detail 容器详情
//	POST /manager/container/container_action 容器操作
//	POST /manager/container/container_egress 容器主动出站隔离开关
//	POST /manager/container/containers_remove 批量删除容器（后台任务）
//	GET  /manager/container/container_logs   容器日志
//	GET  /manager/container/images           镜像列表
//	GET  /manager/container/image_detail     镜像详情
//	POST /manager/container/image_import     导入镜像归档
//	POST /manager/container/image_export     导出镜像归档（后台任务）
//	POST /manager/container/image_remove     删除镜像
//	POST /manager/container/build_cache_prune 清理未使用的构建缓存
//	GET  /manager/container/registry         镜像仓库列表（分页）
//	POST /manager/container/registry         新增镜像仓库
//	POST /manager/container/registry_update  编辑镜像仓库
//	POST /manager/container/registry_remove  删除镜像仓库
//	POST /manager/container/registry_test    测试未保存配置的网络与登录
//	POST /manager/container/registry_check   镜像仓库连接检测
//	GET  /manager/container/registry_check_settings 镜像仓库凭据定时检测设置
//	PUT  /manager/container/registry_check_settings 保存镜像仓库凭据定时检测设置
//	GET  /manager/container/builders           构建器列表（Docker Buildx）
//	POST /manager/container/builder_create    创建构建器
//	POST /manager/container/builder_use       设置当前构建器
//	POST /manager/container/builder_bootstrap 启动构建器
//	POST /manager/container/builder_stop      停止构建器
//	POST /manager/container/builder_remove    删除构建器
//	POST /manager/container/builder_prune     清理构建器缓存
//	GET  /manager/container/image_update_check 镜像更新检测（本地与远端摘要对比）
//	POST /manager/container/image_update     拉取镜像更新（后台任务）
//	POST /manager/container/image_pull       手动拉取镜像（按引用，经镜像站加速）
//	GET  /manager/container/networks         网络列表
//	POST /manager/container/network_create   创建网络（IPv4/IPv6 双栈）
//	POST /manager/container/network_update   更新网络配置（IPv4/IPv6 开关、子网、网关、选项）
//	POST /manager/container/network_remove   删除网络
//	POST /manager/container/network_connect  连接容器到网络
//	POST /manager/container/network_disconnect 断开容器与网络
//	GET  /manager/container/volumes          卷列表
//	GET  /manager/container/volume_detail    卷详情（含正在使用该卷的容器）
//	POST /manager/container/volume_create    创建卷
//	POST /manager/container/volume_remove    删除卷
//	GET  /manager/container/infra_clean      网络 / 卷清理候选（kind=network|volume）
//	POST /manager/container/infra_clean      批量清理网络 / 卷
//	GET  /manager/container/container_export     容器配置导出（单容器 compose YAML）
//	GET  /manager/container/container_export_all 容器配置全量导出（ZIP）
//	GET  /manager/container/container_stats      容器资源使用率（百分比 + 详情计数）
//	GET  /manager/container/container_size       容器磁盘占用（按需）
//	GET  /manager/container/daemon_logs          Docker 服务最近 200 条日志
//	POST /manager/container/daemon_restart       安全重启守护进程（备份 + 失败还原 + 日志）
//	GET  /manager/container/mirror_sources       镜像加速源列表 + 面板/系统当前配置
//	POST /manager/container/mirror_sources_refresh 强制刷新加速源
//	POST /manager/container/mirror_pool          保存镜像池（增删站点 / 恢复自动站点池）
//	POST /manager/container/mirror_system        应用为系统加速（daemon.json + 安全重启）
package container

import (
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"

	"github.com/gin-gonic/gin"
)

// Handler 容器管理域路由处理器。
type Handler struct {
	svc *containersvc.Service // Docker 业务服务（容器/镜像/网络/卷/编排管理）
}

// New 创建容器管理处理器（不传时使用共享实例）。
func New(svc *containersvc.Service) *Handler {
	if svc == nil {
		svc = containersvc.Svc
	}
	return &Handler{svc: svc}
}

// Register 注册路由（需登录）。按资源域分组注册，见各 register*Routes。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET(`runtime`, h.Runtime)
	g.GET(`engine_capabilities`, h.EngineCapabilities)
	g.GET(`events`, h.ContainerEvents)
	g.GET(`kiri_config`, h.KiriConfigGet)
	g.PUT(`kiri_config`, h.KiriConfigSave)
	h.registerContainerRoutes(g)
	h.registerImageRoutes(g)
	h.registerBuilderRoutes(g)
	h.registerLXCRoutes(g)
	h.registerInfraRoutes(g)
	h.registerComposeRoutes(g)
	h.registerDaemonRoutes(g)
}

// registerContainerRoutes 容器域：列表 / 详情 / 操作 / 日志 / 导出 / 资源与票据。
func (h *Handler) registerContainerRoutes(g *gin.RouterGroup) {
	g.GET(`info`, h.Info)
	g.POST(`info/refresh`, h.InfoRefresh)
	g.GET(`containers`, h.Containers)
	g.GET(`container_detail`, h.ContainerDetail)
	g.GET(`container_files`, h.ContainerFiles)
	g.GET(`container_file_download`, h.ContainerFileDownload)
	g.POST(`container_file_upload`, h.ContainerFileUpload)
	g.GET(`container_heal_policy`, h.ContainerHealPolicyGet)
	g.POST(`container_heal_policy`, h.ContainerHealPolicySave)
	g.GET(`lxc_snapshots`, h.LXCSnapshots)
	g.POST(`lxc_snapshot_create`, h.LXCSnapshotCreate)
	g.POST(`lxc_snapshot_restore`, h.LXCSnapshotRestore)
	g.POST(`lxc_snapshot_remove`, h.LXCSnapshotRemove)
	g.POST(`container_action`, h.ContainerAction)
	g.POST(`container_update`, h.ContainerUpdate)
	g.POST(`container_egress`, h.ContainerEgress)
	g.POST(`containers_remove`, h.ContainerRemoveSubmit)
	g.POST(`container_create`, h.ContainerCreate)
	g.POST(`container_rename`, h.ContainerRename)
	g.POST(`container_commit`, h.ContainerCommit)
	g.GET(`container_logs`, h.ContainerLogs)
	g.GET(`container_export`, h.ContainerExport)
	g.GET(`container_export_all`, h.ContainerExportAll)
	g.GET(`container_stats`, h.ContainerStats)
	g.GET(`container_size`, h.ContainerSize)
	g.POST(`terminal_ticket`, h.TerminalTicket)
	// 容器 / 编排日志流：登录态签发票据，WS 凭票据连接（配置在 WS 内下发）
	g.POST(`logs_ticket`, h.LogsTicket)
}

// registerImageRoutes 镜像与镜像仓库域：镜像管理 / 更新检测 / 拉取 / 仓库 CRUD。
func (h *Handler) registerImageRoutes(g *gin.RouterGroup) {
	g.GET(`images`, h.Images)
	g.GET(`image_detail`, h.ImageDetail)
	g.POST(`image_import`, h.ImageImport)
	g.POST(`image_export`, h.ImageExport)
	g.POST(`image_remove`, h.ImageRemove)
	g.GET(`registry`, h.RegistryList)
	g.POST(`registry`, h.RegistryCreate)
	g.POST(`registry_update`, h.RegistryUpdate)
	g.POST(`registry_remove`, h.RegistryRemove)
	g.POST(`registry_test`, h.RegistryTest)
	g.POST(`registry_check`, h.RegistryCheck)
	g.GET(`registry_check_settings`, h.RegistryCheckSettings)
	g.PUT(`registry_check_settings`, h.RegistryCheckSettingsSave)
	g.GET(`image_update_check`, h.ImageUpdateCheck)
	g.POST(`image_update`, h.ImageUpdate)
	g.POST(`image_pull`, h.ImagePull)
	g.POST(`image_sync`, h.ImageSync)
	g.POST(`image_build`, h.ImageBuild)
	g.POST(`image_scan`, h.ImageScan)
	g.GET(`image_clean`, h.ImageClean)
	g.POST(`image_clean`, h.ImageCleanSubmit)
	g.POST(`build_cache_prune`, h.BuildCachePrune)
}

// registerBuilderRoutes Docker Buildx 构建器域：列表 / 创建 / 切换 / 启停 / 清理缓存 / 删除。
func (h *Handler) registerBuilderRoutes(g *gin.RouterGroup) {
	g.GET(`builders`, h.Builders)
	g.POST(`builder_create`, h.BuilderCreate)
	g.POST(`builder_use`, h.BuilderUse)
	g.POST(`builder_bootstrap`, h.BuilderBootstrap)
	g.POST(`builder_stop`, h.BuilderStop)
	g.POST(`builder_remove`, h.BuilderRemove)
	g.POST(`builder_prune`, h.BuilderPrune)
}

// registerInfraRoutes 网络与卷域：网络 / 卷管理、清理候选与批量清理。
func (h *Handler) registerInfraRoutes(g *gin.RouterGroup) {
	g.GET(`networks`, h.Networks)
	g.GET(`lxc_bridges`, h.LxcBridges)
	g.GET(`lxc_network_interfaces`, h.LxcNetworkInterfaces)
	g.GET(`network_detail`, h.NetworkDetail)
	g.POST(`network_create`, h.NetworkCreate)
	g.POST(`network_update`, h.NetworkUpdate)
	g.POST(`network_remove`, h.NetworkRemove)
	g.POST(`network_connect`, h.NetworkConnect)
	g.POST(`network_disconnect`, h.NetworkDisconnect)
	g.GET(`volumes`, h.Volumes)
	g.GET(`volume_detail`, h.VolumeDetail)
	g.POST(`volume_create`, h.VolumeCreate)
	g.POST(`volume_remove`, h.VolumeRemove)
	g.GET(`infra_clean`, h.InfraClean)
	g.POST(`infra_clean`, h.InfraCleanSubmit)
}

// registerComposeRoutes 编排域：compose 列表 / 文件 / 日志 / 环境变量 / 操作。
func (h *Handler) registerComposeRoutes(g *gin.RouterGroup) {
	g.GET(`compose`, h.Composes)
	g.POST(`compose_create`, h.ComposeCreate)
	g.GET(`compose_containers`, h.ComposeContainers)
	g.GET(`compose_ports`, h.ComposePorts)
	g.GET(`compose_file`, h.ComposeFile)
	g.PUT(`compose_file`, h.ComposeSave)
	g.GET(`compose_logs`, h.ComposeLogs)
	g.GET(`compose_env`, h.ComposeEnv)
	g.PUT(`compose_env`, h.ComposeEnvSave)
	g.GET(`compose_dir`, h.ComposeDir)
	g.GET(`compose_dir_host`, h.ComposeDirHost)
	g.GET(`compose_file_read`, h.ComposeFileRead)
	g.POST(`compose_action`, h.ComposeAction)
	g.POST(`compose_recreate`, h.ComposeRecreate)
	g.POST(`compose_delete`, h.ComposeDelete)
}

// registerDaemonRoutes 守护进程与镜像加速域：daemon 配置 / 重启 / 日志与加速源。
func (h *Handler) registerDaemonRoutes(g *gin.RouterGroup) {
	g.GET(`daemon_config`, h.DaemonConfigGet)
	g.PUT(`daemon_config`, h.DaemonConfigUpdate)
	g.GET(`daemon_status`, h.DaemonStatusGet)
	g.POST(`daemon_restart`, h.DaemonRestart)
	g.GET(`daemon_logs`, h.DaemonLogs)
	g.GET(`mirror_sources`, h.MirrorSources)
	g.POST(`mirror_sources_refresh`, h.MirrorSourcesRefresh)
	g.POST(`mirror_pool`, h.MirrorPoolSave)
	g.POST(`mirror_system`, h.MirrorSystemApply)
	g.GET(`pull_strategy`, h.PullStrategyGet)
	g.POST(`pull_strategy`, h.PullStrategySave)
}

// RegisterPublic 注册免登录路由（容器 WebSocket 终端与日志流，一次性票据鉴权）。
func (h *Handler) RegisterPublic(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
	g.GET(`log_stream`, h.LogStream)
}

// RegisterAgentWS 注册 agent 链 WebSocket 端点（容器终端 / 日志流）。
//
// 票据签发端点（terminal_ticket / logs_ticket）已随 Register 挂上 agent 链，
// 这里补齐 WS 端点本身：浏览器先经反代 REST 向目标节点取票据，再凭票据经
// 主节点 WS 反代连接到目标节点核销。链级鉴权由 NodeTokenAuth（X-Node-Token）
// 承担，与登录链的 RegisterPublic 互不冲突（前缀不同）。
func (h *Handler) RegisterAgentWS(g *gin.RouterGroup) {
	g.GET(`terminal`, h.Terminal)
	g.GET(`log_stream`, h.LogStream)
}
