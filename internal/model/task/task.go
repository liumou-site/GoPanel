// Package task 后台任务中心的数据模型。
//
// 借鉴 1Panel 的任务中心：单表任务（UUID 主键 + 分组/操作/状态/当前步骤/进度/
// 日志），任务由各业务域创建（应用安装等），HTTP 请求只负责创建任务并立即返回。
// 日志本体落文件（service/tasklog），任务行只留结构化字段与日志尾部片段。
//
// 除了「做了什么」，任务还得说清「怎么做的」：凡是执行过系统命令 / 容器内
// 命令 / 镜像引擎请求的任务，都要在 Commands 里留下可核对的命令行原文
// （见 service/task.Runner.Exec / RecordCommand）。
package task

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Task 后台任务实体（任务中心）
type Task struct {
	Id                string `gorm:"primaryKey;column:id;size:40" json:"id"`                  // 任务 ID（UUID）
	Type              string `gorm:"column:type;size:30;index" json:"type"`                   // 任务分组：app / upgrade
	Operate           string `gorm:"column:operate;size:30" json:"operate"`                   // 操作：install / uninstall / upgrade / check
	ResourceUuid      string `gorm:"column:resource_uuid;size:36;index" json:"resource_uuid"` // 关联资源 UUID（如证书 uuid）
	Name              string `gorm:"column:name;size:120" json:"name"`                        // 显示名，如「安装 [nginx]」
	Status            string `gorm:"column:status;size:20;index" json:"status"`               // running / success / failed / canceled
	CurrentStep       string `gorm:"column:current_step;size:200" json:"current_step"`        // 当前步骤名
	Progress          int    `gorm:"column:progress" json:"progress"`                         // 进度 0-100（按步骤数折算）
	Result            string `gorm:"column:result;size:500" json:"result"`                    // 成功摘要（如「证书 example.com 有效期至 …」），用于通知与前端展示
	ErrorMsg          string `gorm:"column:error_msg;type:text" json:"error_msg"`             // 失败原因（完整原文，可能包含完整命令输出）
	ArtifactPath      string `gorm:"column:artifact_path;size:500" json:"-"`                  // 任务产物绝对路径（仅服务端下载用，不向前端暴露路径）
	ArtifactExpiresAt uint   `gorm:"-" json:"artifact_expires_at,omitempty"`                  // 产物过期时间（Unix 秒，查询时由文件 mtime + 保留策略计算）
	Logs              string `gorm:"column:logs;type:text" json:"logs,omitempty"`             // 任务日志尾部片段（完整日志见日志文件）
	Commands          string `gorm:"column:commands;type:text" json:"commands,omitempty"`     // 执行过的完整命令（每行一条，换行分隔；列表接口置空）
	ForceStop         bool   `gorm:"column:force_stop" json:"force_stop"`                     // 是否允许强制终止（安装类等「无害任务」为 true；升级等中途终止可能留下半成品，不允许）
	Created           uint   `gorm:"column:created" json:"created"`                           // 创建时间（Unix 秒）
	Updated           uint   `gorm:"column:updated" json:"updated"`                           // 最近更新（Unix 秒）
	// ServerTime 服务器当前时间（Unix 秒，仅查询时填充、不落库）：前端据此校准
	// 任务耗时，避免浏览器与服务端时钟偏差时「已耗时」显示失准。
	ServerTime uint `gorm:"-" json:"server_time,omitempty"`
}

// TableName 表名
func (Task) TableName() string { return `panel_task` }

// 任务状态取值
const (
	// StatusRunning 执行中
	StatusRunning = `running`
	// StatusSuccess 成功
	StatusSuccess = `success`
	// StatusFailed 失败
	StatusFailed = `failed`
	// StatusCanceled 已取消（面板重启中断 / 用户取消）
	StatusCanceled = `canceled`
)

// 任务分组（type）
const (
	// TypeApp 应用商店
	TypeApp = `app`
	// TypeUpgrade 面板升级
	TypeUpgrade = `upgrade`
	// TypeCertificate 证书签发/续期
	TypeCertificate = `certificate`
	// TypeDocker 容器管理（编排更新等）
	TypeDocker = `docker`
	// TypeService 系统服务（宿主机服务在线安装等）
	TypeService = `service`
	// TypeSettings 系统设置（主机名 / 时区 / 时间同步测试等）
	TypeSettings = `settings`
	// TypeData 面板数据（全量备份导出 / 导入等）
	TypeData = `data`
	// TypeBackup 备份中心（应用 / 数据库 / 目录备份与恢复）
	TypeBackup = `backup`
	// TypeDesktop 宿主机远程桌面（一键快捷配置等）
	TypeDesktop = `desktop`
	// TypeLXC LXC 容器管理（模板镜像拉取等）
	TypeLXC = `lxc`
	// TypeVirus 病毒扫描（目录扫描 / 病毒库更新）
	TypeVirus = `virus`
	// TypeHostNode 主机节点（批量检查更新 / 批量下发升级）
	TypeHostNode = `hostnode`
	// TypeWaf WAF（引擎安装 / CRS 规则集安装）
	TypeWaf = `waf`
)

// 任务操作（operate）
const (
	// OperateInstall 安装
	OperateInstall = `install`
	// OperateUpgrade 升级
	OperateUpgrade = `upgrade`
	// OperateStoreAutoUpdate 应用自动更新（扫描可更新应用并逐个升级）
	OperateStoreAutoUpdate = `store_auto_update`
	// OperateIssue 签发
	OperateIssue = `issue`
	// OperateRenew 续期
	OperateRenew = `renew`
	// OperateComposeUpdate 编排更新（强制拉取镜像 + 重建容器）
	OperateComposeUpdate = `compose_update`
	// OperateComposeCreate 创建编排（写文件 + 拉取镜像 + 启动服务）
	OperateComposeCreate = `compose_create`
	// OperateImageUpdate 镜像更新（拉取远程最新镜像）
	OperateImageUpdate = `image_update`
	// OperateImagePull 手动拉取镜像（按引用拉取，本地有没有都行）
	OperateImagePull = `image_pull`
	// OperateImageSync 镜像跨引擎同步（源引擎 save → 目标引擎 load）
	OperateImageSync = `image_sync`
	// OperateImageBuild 镜像构建（tar 上下文 + Dockerfile）
	OperateImageBuild = `image_build`
	// OperateImageScan 镜像漏洞扫描（Trivy JSON 输出）
	OperateImageScan = `image_scan`
	// OperateServiceInstall 宿主机服务在线安装
	OperateServiceInstall = `service_install`
	// OperateContainerCreate 创建容器（镜像检查/拉取 + 创建 + 启动）
	OperateContainerCreate = `container_create`
	// OperateContainerRemove 容器批量删除（逐条 force 删除并汇总结果）
	OperateContainerRemove = `container_remove`
	// OperateImageClean 镜像清理（按模式 / ID 批量删除并汇总释放空间）
	OperateImageClean = `image_clean`
	// OperateInfraClean 容器 / 网络 / 卷清理（批量删除并汇总释放空间）
	OperateInfraClean = `infra_clean`
	// OperateImport 导入（全量数据 / 镜像归档恢复）
	OperateImport = `import`
	// OperateExport 导出（全量数据 / 容器配置打包）
	OperateExport = `export`
	// OperateBackup 备份（备份中心：应用 / 数据库 / 目录）
	OperateBackup = `backup`
	// OperateRestore 恢复（备份中心：从备份包还原目标）
	OperateRestore = `restore`
	// OperateRepoSync 应用商店仓库源同步（拉取索引与应用清单）
	OperateRepoSync = `repo_sync`
	// OperateUpdateCheck 已安装应用更新检测（只检测已安装应用，不扫描商店仓库）
	OperateUpdateCheck = `update_check`
	// OperateDesktopSetup 远程桌面一键快捷配置（Debian/Ubuntu 安装依赖与写配置）
	OperateDesktopSetup = `desktop_setup`
	// OperateTimeSyncTest NTP 服务器连通性测试（后台查询，结果见任务摘要）
	OperateTimeSyncTest = `time_sync_test`
	// OperateLXCImagePull 拉取 LXC 模板镜像（下载 rootfs 与元数据到 LXC 缓存）
	OperateLXCImagePull = `lxc_image_pull`
	// OperateLXCTemplateCreate 把 LXC 容器制作为本地模板镜像（停容器 → 打包 rootfs → 恢复运行）
	OperateLXCTemplateCreate = `lxc_template_create`
	// OperateScan 病毒扫描（遍历目标路径并逐文件检测）
	OperateScan = `scan`
	// OperateDefsUpdate 病毒库更新（freshclam / 重启 ClamAV 容器）
	OperateDefsUpdate = `defs_update`
	// OperateLXCClone LXC 克隆容器（复制 rootfs 与附加磁盘）
	OperateLXCClone = `lxc_clone`
	// OperateLXCExport LXC 导出容器 rootfs 归档（产物可下载）
	OperateLXCExport = `lxc_export`
	// OperateLXCCreate 从镜像创建 LXC 容器（预检 → rootfs → 配置 → 启动确认）
	OperateLXCCreate = `lxc_create`
	// OperateExportPackage 商店离线安装组合包导出（docker save + gzip，产物可下载）
	OperateExportPackage = `export_package`
	// OperateContainerCommit 容器提交为镜像（docker commit）
	OperateContainerCommit = `container_commit`
	// OperateBuildCachePrune Docker 构建缓存清理
	OperateBuildCachePrune = `build_cache_prune`
	// OperateWafEngineInstall WAF 引擎安装（coraza-nginx 编译注入）
	OperateWafEngineInstall = `engine_install`
	// OperateWafCrsInstall WAF CRS 规则集下载安装
	OperateWafCrsInstall = `crs_install`
	// OperateDownload 备份包下载（远端拉回本地，产物可下载）
	OperateDownload = `download`
	// OperateNodeUpgradeCheck 主机节点批量检查更新
	OperateNodeUpgradeCheck = `upgrade_check`
	// OperateNodeUpgradePush 主机节点批量下发升级指令
	OperateNodeUpgradePush = `upgrade_push`
)

// InstallTaskRunning 安装任务进行中的状态值（安装记录 status 字段）：
// 任务已创建但尚未登记完成，前端据此把应用卡片标为「安装中」。
const InstallTaskRunning = `installing`

// ValidStatus 校验状态筛选取值
func ValidStatus(v string) bool {
	switch v {
	case StatusRunning, StatusSuccess, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// IsTerminal 任务是否已结束
func (m *Task) IsTerminal() bool {
	return !strings.EqualFold(m.Status, StatusRunning)
}

// NormalizeLogs 清洗日志文本
func NormalizeLogs(s string) string {
	return strings.TrimSpace(s)
}

// CreatedAtText 创建时间文本（预留格式化能力）
func (m *Task) CreatedAtText() string {
	return time.Unix(util.ToInt64(m.Created), 0).Format(`2006-01-02 15:04:05`)
}
