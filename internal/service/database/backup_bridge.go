// backup_bridge.go 备份中心复用入口：向任意路径 dump / 从任意路径恢复。
//
// 原 Create / Recover 只在实例备份目录（data/backup/database/...）内工作，
// 备份中心需要把库 dump 进应用备份包、再从包内恢复，这里补两个
// 「显式路径」入口，转发给既有引擎实现（行为与原路径完全一致）。
package database

import (
	"strings"

	database "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// DumpToFile 将实例的指定库 dump 到任意 fileBase（不带 .gz 后缀，引擎自动补）。
// dbName 语义与 Create 一致：空 = 整实例，`*` = 全库。
// 返回最终落盘文件路径。
func (b *BackupService) DumpToFile(instanceUuid, dbName, fileBase string) (string, error) {
	item, err := b.svc.GetByUuid(instanceUuid)
	if err != nil {
		return ``, ErrNotFound
	}
	typ := database.NormalizeType(item.Type)
	switch typ {
	case database.TypeMySQL:
		return b.backupMysql(item, dbName, fileBase)
	case database.TypePostgresql:
		return b.backupPg(item, dbName, fileBase)
	case database.TypeRedis:
		return b.backupRedis(item, fileBase)
	case database.TypeMongodb:
		return b.backupMongo(item, dbName, fileBase)
	default:
		return ``, ErrUnsupportedType
	}
}

// RecoverFromFile 从任意路径的备份文件恢复到实例的指定库。
// dbName 语义与 Recover 一致：MySQL / PostgreSQL 必须指定目标库名。
func (b *BackupService) RecoverFromFile(instanceUuid, dbName, file string) error {
	item, err := b.svc.GetByUuid(instanceUuid)
	if err != nil {
		return ErrNotFound
	}
	typ := database.NormalizeType(item.Type)
	if !safeName(item.Name) {
		return ErrInvalidInput
	}
	if strings.Compare(dbName, ``) != 0 && strings.Compare(dbName, `*`) != 0 && !safeName(dbName) {
		return ErrInvalidInput
	}
	switch typ {
	case database.TypeMySQL:
		return b.recoverMysql(item, dbName, file)
	case database.TypePostgresql:
		return b.recoverPg(item, dbName, file)
	case database.TypeRedis:
		return b.recoverRedis(item, file)
	case database.TypeMongodb:
		return b.recoverMongo(item, dbName, file)
	default:
		return ErrUnsupportedType
	}
}

// DumpToFile 备份中心入口（转发到备份服务）。
func (s *Service) DumpToFile(instanceUuid, dbName, fileBase string) (string, error) {
	return s.bsvc.DumpToFile(instanceUuid, dbName, fileBase)
}

// RecoverFromFile 备份中心入口（转发到备份服务）。
func (s *Service) RecoverFromFile(instanceUuid, dbName, file string) error {
	return s.bsvc.RecoverFromFile(instanceUuid, dbName, file)
}
