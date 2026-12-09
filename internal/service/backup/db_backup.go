// db_backup.go 数据库备份执行体：实例指定库 dump → 整包（manifest + db/*.sql.gz）。
package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
)

// dbManifest 数据库备份包元数据。
type dbManifest struct {
	Version      string `json:"version"`       // 包格式版本
	Target       string `json:"target"`        // 固定 backupdata.TargetDatabase
	InstanceUuid string `json:"instance_uuid"` // 实例 UUID
	InstanceName string `json:"instance_name"` // 实例名
	DbType       string `json:"db_type"`       // 归一化类型
	DbName       string `json:"db_name"`       // 库名（空 = 整实例，`*` = 全库）
	CreatedAt    int64  `json:"created_at"`    // 备份时间
}

// buildDatabasePackage 组装数据库备份包（rec.TargetId 为实例 ID；rec.DetailName 为库名）。
func (s *Service) buildDatabasePackage(rec *backupdata.BackupRecord) (string, int64, error) {
	instance, err := dbrepo.New().GetBy(&dbmodel.QueryRequest{Id: rec.TargetId})
	if err != nil {
		return ``, 0, err
	}
	rec.TargetName = instance.Name
	manifest := &dbManifest{
		Version:      manifestVersion,
		Target:       backupdata.TargetDatabase,
		InstanceUuid: instance.Uuid,
		InstanceName: instance.Name,
		DbType:       dbmodel.NormalizeType(instance.Type),
		DbName:       rec.DetailName,
		CreatedAt:    time.Now().Unix(),
	}
	tmpDir, err := os.MkdirTemp(backupTmpDir(), `db-`)
	if err != nil {
		return ``, 0, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	if err = writeJSONFile(filepath.Join(tmpDir, `manifest.json`), manifest); err != nil {
		return ``, 0, err
	}
	// dump（文件名 db.sql.gz；与 manifest 里的库名解耦，恢复时以清单为准）
	base := filepath.Join(tmpDir, `db`, `dump`)
	if _, err = s.dumpDatabase(instance.Uuid, rec.DetailName, base); err != nil {
		return ``, 0, fmt.Errorf(`dump 失败: %w`, err)
	}
	if rec.Manifest, err = marshalJSONText(manifest); err != nil {
		return ``, 0, err
	}
	finalPath := filepath.Join(backupRoot(), targetBackupDir(rec.TargetType, rec.TargetName), backupFileName(rec.TargetName))
	entries, err := listDirEntries(tmpDir)
	if err != nil {
		return ``, 0, err
	}
	if err = tarGzEntries(tmpDir, entries, finalPath); err != nil {
		return ``, 0, err
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return ``, 0, err
	}
	return finalPath, info.Size(), nil
}

// restoreDatabasePackage 从备份包还原数据库（dump 导入由数据库引擎完成）。
func (s *Service) restoreDatabasePackage(rec *backupdata.BackupRecord) error {
	tmpDir, err := os.MkdirTemp(backupTmpDir(), `dbrestore-`)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	pkgFile, err := s.materializeRecord(rec, tmpDir)
	if err != nil {
		return err
	}
	extractDir := filepath.Join(tmpDir, `unpacked`)
	if err = os.MkdirAll(extractDir, 0o750); err != nil {
		return err
	}
	if err = untarGz(pkgFile, extractDir); err != nil {
		return fmt.Errorf(`解包失败: %w`, err)
	}
	manifest := &dbManifest{}
	if err = readJSONFile(filepath.Join(extractDir, `manifest.json`), manifest); err != nil { // #nosec G304 -- 解包目录内固定文件
		return ErrManifestInvalid
	}
	if strings.Compare(manifest.Target, backupdata.TargetDatabase) != 0 || strings.Compare(manifest.InstanceUuid, ``) == 0 {
		return fmt.Errorf(`%w: 不是数据库备份包`, ErrManifestInvalid)
	}
	// 包内 dump 文件名由类型决定（dump.sql.gz / dump.rdb / dump.gz）
	dumpFile := filepath.Join(extractDir, `db`, dbDumpFileName(manifest.DbType)) // #nosec G304 -- 包内固定路径
	if _, err = os.Stat(dumpFile); err != nil {
		// 兼容：引擎扩展名差异时取 db/ 下唯一文件回退
		dumpFile, err = soleFileIn(filepath.Join(extractDir, `db`))
		if err != nil {
			return ErrManifestInvalid
		}
	}
	return dbSvc().RecoverFromFile(manifest.InstanceUuid, manifest.DbName, dumpFile)
}

// dbDumpFileName 按数据库类型返回包内 dump 文件名（与引擎产物扩展名一致）。
func dbDumpFileName(dbType string) string {
	switch dbType {
	case dbmodel.TypeRedis:
		return `dump.rdb`
	case dbmodel.TypeMongodb:
		return `dump.gz`
	default:
		return `dump.sql.gz`
	}
}

// soleFileIn 返回目录内唯一文件（无文件或多个文件时报错）。
func soleFileIn(dir string) (string, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return ``, err
	}
	var found string
	for _, item := range items {
		if item.IsDir() {
			continue
		}
		if strings.Compare(found, ``) != 0 {
			return ``, fmt.Errorf(`db 目录内存在多个 dump 文件，无法定位`)
		}
		found = filepath.Join(dir, item.Name())
	}
	if strings.Compare(found, ``) == 0 {
		return ``, fmt.Errorf(`db 目录内没有 dump 文件`)
	}
	return found, nil
}

// marshalJSONText JSON 序列化为字符串。
func marshalJSONText(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return ``, err
	}
	return string(data), nil
}

// writeJSONFile JSON 落盘。
func writeJSONFile(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, ``, `  `)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600) // #nosec G304 -- 备份临时目录内固定文件名
}

// readJSONFile 读取 JSON。
func readJSONFile(path string, v interface{}) error {
	data, err := os.ReadFile(path) // #nosec G304 -- 调用方约束的包内路径
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
