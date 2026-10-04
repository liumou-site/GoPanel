// 数据库迁移（GORM AutoMigrate）。
// 每张表逐个迁移并双写初始化日志（主日志 + db-init.log，默认 /var/log/gopanel），
// 便于获取每次数据表初始化的完整过程信息。
package store

import (
	bastiondata "cnb.cool/liumou.site/GoPanel/internal/model/bastion"
	certificatedata "cnb.cool/liumou.site/GoPanel/internal/model/certificate"
	databasedata "cnb.cool/liumou.site/GoPanel/internal/model/database"
	dnsaccountdata "cnb.cool/liumou.site/GoPanel/internal/model/dnsaccount"
	hostnodedata "cnb.cool/liumou.site/GoPanel/internal/model/hostnode"
	kvdata "cnb.cool/liumou.site/GoPanel/internal/model/kv"
	ngingdata "cnb.cool/liumou.site/GoPanel/internal/model/nging"
	proxydata "cnb.cool/liumou.site/GoPanel/internal/model/proxy"
	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou.site/GoPanel/internal/model/task"
	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
	"go.uber.org/zap"
	"gorm.io/gorm"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"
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
	logger.DBInitEnd(`数据库迁移全部完成`, zap.Int(`tables`, len(models)))
	// 一次性数据迁移：旧版 upstream_node（节点挂在上游下）→ 节点资源 + 绑定关系
	if err := migrateLegacyUpstreamNodes(db); err != nil {
		logger.DBInitError(`上游节点绑定数据迁移失败`, zap.Error(err))
		return err
	}
	return nil
}

// migrateModels 迁移模型清单
func migrateModels() []tabler {
	return []tabler{
		// 自有业务表
		&upstreamdata.Upstream{},
		&upstreamdata.Node{},
		&upstreamdata.NodeBind{},
		&proxydata.ReverseProxy{},
		&proxydata.UpstreamBind{},
		&hostnodedata.HostNode{},
		&bastiondata.Host{},
		&bastiondata.HostGroup{},
		&bastiondata.Session{},
		&kvdata.KV{},
		&taskdata.Task{},
		&storedata.Repo{},
		&storedata.App{},
		&storedata.Installed{},
		&certificatedata.Certificate{},
		&dnsaccountdata.Account{},
		// 数据库管理（实例/账号/授权/各类型库记录）
		&databasedata.Database{},
		&databasedata.DatabaseUser{},
		&databasedata.DatabaseGrant{},
		&databasedata.DatabaseMysql{},
		&databasedata.DatabasePostgresql{},
		&databasedata.DatabaseMongodb{},
		// nging 框架表（登录/权限/设置/任务）
		&ngingdata.User{},
		&ngingdata.LoginLog{},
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
