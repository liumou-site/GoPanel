// 数据库迁移（GORM AutoMigrate）。
// 每张表逐个迁移并双写初始化日志（主日志 + db-init.log，默认 /var/log/gopanel），
// 便于获取每次数据表初始化的完整过程信息。
package store

import (
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	databasedata "cnb.cool/liumou178/GoPanel/internal/model/database"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	rbacdata "cnb.cool/liumou178/GoPanel/internal/model/rbac"
	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"go.uber.org/zap"
	"gorm.io/gorm"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// tabler 表名提供者（model 均实现 TableName）
type tabler interface{ TableName() string }

// Migrate 幂等迁移全部表（补齐缺失的表与列）。
// 日志：开始/结束进主日志；逐表明细进终端与 db-init.log。
// 任一表迁移失败即返回错误并双写记录失败表。
func Migrate(db *gorm.DB) error {
	models := migrateModels()
	logger.DBInitStart(`数据库迁移开始`, zap.Int(`tables`, len(models)))
	for _, m := range models {
		if err := db.AutoMigrate(m); err != nil {
			logger.DBInitError(`数据库迁移失败`,
				zap.String(`table`, m.TableName()),
				zap.Error(err),
			)
			logger.DBInitEnd(`数据库迁移中止`, zap.String(`table`, m.TableName()))
			return err
		}
		logger.DBInit(`数据库迁移完成`, zap.String(`table`, m.TableName()))
	}
	if err := migrateLegacyNodeProtocol(db); err != nil {
		logger.DBInitError(`旧上游协议迁移到后端节点失败`, zap.Error(err))
		return err
	}
	logger.DBInitEnd(`数据库迁移全部完成`, zap.Int(`tables`, len(models)))
	return nil
}

// migrateModels 迁移模型清单
func migrateModels() []tabler {
	return []tabler{
		// 自有业务表
		&upstreamdata.Upstream{},
		&upstreamdata.Node{},
		&upstreamdata.NodeBind{},
		// GitHub 加速自定义站点（健康状态与故障冷却落库；内置/动态节点不落库）
		&githubsitedata.Site{},
		&proxydata.ReverseProxy{},
		&hostnodedata.HostNode{},
		&firewalldata.PortForwardRecord{},
		// 节点接入申请（子节点主动申请 → 管理员审批 → 下发专属 API Key）
		&hostnodedata.NodeApply{},
		// 节点性能时序样本（60 秒 × 7 天保留窗口，见 model/hostnode.Metric.go）
		&hostnodedata.NodeMetric{},
		&registrydata.Registry{},
		// 镜像仓库与 Docker 兼容引擎的绑定（endpoint 维度）
		&registrydata.RegistryEngine{},
		// 容器主动出站隔离策略（规则在 DOCKER-USER，本表只存用户意图）
		&containerdata.EgressPolicy{},
		// LXC 宿主机目录绑定组（组是模板，应用时复制到容器配置）
		&containerdata.LXCBindGroup{},
		&containerdata.LXCBindGroupItem{},
		&bastiondata.Host{},
		&bastiondata.HostGroup{},
		&bastiondata.Session{},
		// 堡垒机命令管控：敏感命令规则 + 命令审计流水 + 终端水印设置
		&bastiondata.CommandRule{},
		&bastiondata.CommandHit{},
		&bastiondata.WatermarkSetting{},
		&kvdata.KV{},
		&taskdata.Task{},
		// AI 平台资产（平台 / 账户 / 最近一次状态与余额）
		&aiassetdata.Platform{},
		&aiassetdata.Account{},
		&aiassetdata.AccountStatus{},
		// 备份中心（账号 / 记录 / 定时计划）
		&backupdata.BackupAccount{},
		&backupdata.BackupRecord{},
		&backupdata.BackupPlan{},
		&notifydata.Message{},
		&storedata.Repo{},
		&storedata.App{},
		&storedata.Installed{},
		// 应用更新记录（手动 / 自动 / runner-go 部署）
		&storedata.UpdateRecord{},
		// 应用版本 tag 快照（每日同步落库，安装向导直接读本地并展示最后更新时间）
		&storedata.AppTag{},
		&certificatedata.Certificate{},
		&dnsaccountdata.Account{},
		// WAF（全局设置 / 自定义规则 / 站点级规则）
		&wafdata.WafSetting{},
		&wafdata.WafCustomRule{},
		&wafdata.WafSiteRule{},
		// 病毒扫描（ClamAV）：设置 / 扫描记录 / 命中记录 / 隔离区
		&virusdata.Setting{},
		&virusdata.Scan{},
		&virusdata.Finding{},
		&virusdata.Quarantine{},
		// 数据库管理（实例/账号/授权/各类型库记录）
		&databasedata.Database{},
		&databasedata.DatabaseUser{},
		&databasedata.DatabaseGrant{},
		&databasedata.DatabaseMysql{},
		&databasedata.DatabasePostgresql{},
		&databasedata.DatabaseMongodb{},
		&databasedata.DBQuickCommand{}, // 数据库终端快捷命令（AutoMigrate 幂等新增）
		// 安装统计端（实例 / 实例×应用 / 公告）：统计端部署时才有数据，
		// 面板本身只写 stat_kv 里的上报设置与自身上报记录（见 service/datashare）
		&statdata.Installation{},
		&statdata.AppInstall{},
		&statdata.Notice{},
		&statdata.RepoMetric{},
		// 升级记录：下载 / 应用 / 回滚 / 看门狗自动回滚的审计留痕（升级页分页展示）
		&upgradedata.UpgradeRecord{},
		// nging 框架表（登录/权限/设置/任务）
		&ngingdata.User{},
		&ngingdata.LoginLog{},
		// 操作日志：面板写操作 / 登录事件 / 访问拦截（ISSUE #198）
		&ngingdata.OperationLog{},
		&ngingdata.CodeVerification{},
		&ngingdata.SendingLog{},
		// RBAC 角色 / 权限 / 用户绑定（auth_*，与旧 nging_user_role* 无关）
		&rbacdata.Role{},
		&rbacdata.RolePermission{},
		&rbacdata.UserRole{},
	}
}
