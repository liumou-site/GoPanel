package store

import (
	"strings"

	kvdata "cnb.cool/liumou178/GoPanel/internal/model/kv"
	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"go.uber.org/zap"
	"gorm.io/gorm"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// gopanelTableRename 历史 nging_* 活表到 gopanel_* 的对应关系。
type gopanelTableRename struct {
	from string
	to   string
}

var gopanelTableRenames = []gopanelTableRename{
	{from: `nging_user`, to: `gopanel_user`},
	{from: `nging_login_log`, to: `gopanel_login_log`},
	{from: `nging_code_verification`, to: `gopanel_code_verification`},
	{from: `nging_sending_log`, to: `gopanel_sending_log`},
	{from: `nging_operation_log`, to: `gopanel_operation_log`},
	{from: `nging_kv`, to: `gopanel_kv`},
}

// legacyNgingTables 已无读写路径的历史表，升级后直接清理。
var legacyNgingTables = []string{
	`nging_config`, `gopanel_config`,
	`nging_task`, `gopanel_task`,
	`nging_task_group`, `gopanel_task_group`,
	`nging_task_log`, `gopanel_task_log`,
	`nging_user_role`, `gopanel_user_role`,
	`nging_user_role_permission`, `gopanel_user_role_permission`,
	`nging_user_oauth`, `gopanel_user_oauth`,
}

// migrateGopanelTableNames 把存量 nging_* 活表重命名为 gopanel_*，保留表内数据。
// 目标表已存在时跳过重命名，避免覆盖升级过程中已经建好的新表。
func migrateGopanelTableNames(db *gorm.DB) error {
	renamed := false
	for _, r := range gopanelTableRenames {
		if !db.Migrator().HasTable(r.from) {
			continue
		}
		if db.Migrator().HasTable(r.to) {
			logger.DBInit(`目标表已存在，跳过旧表重命名`,
				zap.String(`from`, r.from),
				zap.String(`to`, r.to),
			)
			continue
		}
		if err := db.Migrator().RenameTable(r.from, r.to); err != nil {
			logger.DBInitError(`旧表重命名失败`,
				zap.String(`from`, r.from),
				zap.String(`to`, r.to),
				zap.Error(err),
			)
			return err
		}
		renamed = true
	}
	if renamed {
		// 老库未跑过基线时，表名改完后补齐新索引与字段，避免残留旧索引名。
		if err := db.AutoMigrate(&ngingdata.User{}, &ngingdata.LoginLog{}, &ngingdata.OperationLog{},
			&ngingdata.CodeVerification{}, &ngingdata.SendingLog{}, &kvdata.KV{}); err != nil {
			logger.DBInitError(`gopanel 表结构补齐失败`, zap.Error(err))
			return err
		}
	}
	return nil
}

// cleanupLegacyNgingSchema 清理 nging_user.role_ids 旧列和已无读写路径的历史表。
func cleanupLegacyNgingSchema(db *gorm.DB) error {
	if db.Migrator().HasTable(`gopanel_user`) && db.Migrator().HasColumn(`gopanel_user`, `role_ids`) {
		stmt := `ALTER TABLE ` + quoteIdentifier(db, `gopanel_user`) + ` DROP COLUMN ` + quoteIdentifier(db, `role_ids`)
		if err := db.Exec(stmt).Error; err != nil {
			logger.DBInitError(`删除 role_ids 旧列失败`, zap.String(`table`, `gopanel_user`), zap.Error(err))
			return err
		}
	}
	if db.Migrator().HasTable(`gopanel_user`) {
		const oldIndex = `idx_nging_user_username`
		if db.Migrator().HasIndex(&ngingdata.User{}, oldIndex) {
			if err := db.Migrator().DropIndex(&ngingdata.User{}, oldIndex); err != nil {
				logger.DBInitError(`删除旧用户名索引失败`, zap.Error(err))
				return err
			}
		}
	}
	for _, table := range legacyNgingTables {
		if !db.Migrator().HasTable(table) {
			continue
		}
		if err := db.Migrator().DropTable(table); err != nil {
			logger.DBInitError(`删除历史表失败`, zap.String(`table`, table), zap.Error(err))
			return err
		}
	}
	for _, r := range gopanelTableRenames {
		if !db.Migrator().HasTable(r.from) || !db.Migrator().HasTable(r.to) {
			continue
		}
		var count int64
		if err := db.Table(r.from).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			logger.DBInit(`旧表仍有数据，保留待人工确认`,
				zap.String(`table`, r.from),
				zap.Int64(`rows`, count),
			)
			continue
		}
		if err := db.Migrator().DropTable(r.from); err != nil {
			logger.DBInitError(`删除空的旧表失败`, zap.String(`table`, r.from), zap.Error(err))
			return err
		}
	}
	return nil
}

// quoteIdentifier 按当前方言包装标识符，供 DROP COLUMN 这类 GORM 无法直接处理的语句使用。
func quoteIdentifier(db *gorm.DB, name string) string {
	if strings.EqualFold(db.Dialector.Name(), `postgres`) {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}
