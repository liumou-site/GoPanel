// 数据库迁移（GORM AutoMigrate）。
// 每张表逐个迁移并双写初始化日志（主日志 + db-init.log，默认 /var/log/gopanel），
// 便于获取每次数据表初始化的完整过程信息。
package store

import (
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	databasedata "cnb.cool/liumou178/GoPanel/internal/model/database"
	dnsaccountdata "cnb.cool/liumou178/GoPanel/internal/model/dnsaccount"
	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	githubsitedata "cnb.cool/liumou178/GoPanel/internal/model/githubsite"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	notifydata "cnb.cool/liumou178/GoPanel/internal/model/notify"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"go.uber.org/zap"
	"gorm.io/gorm"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// tabler 表名提供者（model 均实现 TableName）
type tabler interface{ TableName() string }

// dropLegacyTables 清理已移除功能遗留的表（含数据）。
// 用 Migrator 的 HasTable / DropTable 而非方言 SQL，兼容 SQLite / MySQL / PostgreSQL。
// 表不存在时直接返回，重复执行无副作用。
func dropLegacyTables(db *gorm.DB) error {
	const table = `sshfs_mount`
	if !db.Migrator().HasTable(table) {
		return nil
	}
	logger.DBInit(`清理已移除功能遗留表`, zap.String(`table`, table))
	if err := db.Migrator().DropTable(table); err != nil {
		logger.DBInitError(`清理遗留表失败`, zap.String(`table`, table), zap.Error(err))
		return err
	}
	logger.DBInit(`遗留表已删除`, zap.String(`table`, table))
	return nil
}

// Migrate 幂等迁移全部表（补齐缺失的表与列）。
// 日志：开始/结束进主日志；逐表明细进终端与 db-init.log。
// 任一表迁移失败即返回错误并双写记录失败表。
func Migrate(db *gorm.DB) error {
	// 已移除功能遗留表清理：SSHFS 内置集成已下线（改由应用商店提供），
	// 存量 sshfs_mount 表及其数据必须彻底删除；放在 AutoMigrate 之前，
	// 保证模型清单移除后也不会被任何路径重新建出。
	if err := dropLegacyTables(db); err != nil {
		logger.DBInitEnd(`数据库迁移中止`, zap.String(`reason`, `遗留表清理失败`))
		return err
	}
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
		// 应用版本 tag 快照（每日同步落库，安装向导直接读本地并展示最后更新时间）
		&storedata.AppTag{},
		&certificatedata.Certificate{},
		&dnsaccountdata.Account{},
		// WAF（全局设置 / 自定义规则 / 站点级规则）
		&wafdata.WafSetting{},
		&wafdata.WafCustomRule{},
		&wafdata.WafSiteRule{},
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
		// nging 框架表（登录/权限/设置/任务）
		&ngingdata.User{},
		&ngingdata.LoginLog{},
		// 操作日志：面板写操作 / 登录事件 / 访问拦截（ISSUE #198）
		&ngingdata.OperationLog{},
		&ngingdata.UserRole{},
		&ngingdata.UserRolePermission{},
		&ngingdata.UserOauth{},
		&ngingdata.Config{},
		&ngingdata.CodeVerification{},
		&ngingdata.SendingLog{},
		&ngingdata.Task{},
		&ngingdata.TaskGroup{},
		&ngingdata.TaskLog{},
	}
}
