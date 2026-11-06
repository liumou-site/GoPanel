// app_backup.go 应用备份执行体：清单 → 工作目录 → 外部挂载 → 关联库 → 整包。
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
)

// backupFileName 生成备份包文件名：<ident>_<时间戳>.tar.gz。
func backupFileName(ident string) string {
	return fmt.Sprintf(`%s_%s.tar.gz`, safeDirName(ident), time.Now().Format(`20060102150405`))
}

// buildAppPackage 组装应用备份包（rec 为待执行的记录；返回包路径与大小）。
func (s *Service) buildAppPackage(rec *backupdata.BackupRecord) (string, int64, error) {
	app, err := s.resolveApp(rec.TargetId)
	if err != nil {
		return ``, 0, err
	}
	rec.TargetName = app.Ident
	manifest := newAppManifest(appManifestParams{
		Ident: app.Ident, AppName: app.AppName, AppType: installedTypeText(app),
		RepoKey: app.RepoKey, WorkDir: app.WorkDir,
	})
	// 关联库发现：失败不阻断（message 留告警，由调用方汇总）
	if dbs, dbName, dbErr := s.detectAppDatabases(app); dbErr == nil && len(dbs) > 0 {
		for _, item := range dbs {
			manifest.Databases = append(manifest.Databases, ManifestDB{
				InstanceUuid: item.Uuid,
				InstanceName: item.Name,
				DbType:       databasemodel.NormalizeType(item.Type),
				DbName:       dbName,
			})
		}
	} else if dbErr != nil {
		rec.Message = `关联库发现失败: ` + dbErr.Error()
	}
	// 外部挂载（工作目录之外的绝对 bind 路径）
	manifest.Mounts = appExternalMounts(appWorkDirAbs(app))

	tmpDir, err := os.MkdirTemp(backupTmpDir(), `app-`)
	if err != nil {
		return ``, 0, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	if err = writeManifest(manifest, tmpDir); err != nil {
		return ``, 0, err
	}
	// 工作目录整体打包（compose + .env + 目录内挂载数据）
	if _, err = os.Stat(app.WorkDir); err != nil {
		return ``, 0, fmt.Errorf(`应用工作目录不存在: %s`, app.WorkDir)
	}
	workDirPkg := filepath.Join(tmpDir, `app`, `workdir.tar.gz`)
	if _, err = tarGzDir(app.WorkDir, workDirPkg); err != nil {
		return ``, 0, fmt.Errorf(`打包工作目录失败: %w`, err)
	}
	// 外部挂载逐个打包（失败即中止：备份不完整宁可失败）
	for i, mount := range manifest.Mounts {
		name := fmt.Sprintf(`mounts/%d.tar.gz`, i)
		if _, err = tarGzDir(mount, filepath.Join(tmpDir, name)); err != nil {
			return ``, 0, fmt.Errorf(`打包挂载目录 %s 失败: %w`, mount, err)
		}
	}
	// 关联库 dump（<name>.sql.gz）
	for i := range manifest.Databases {
		db := &manifest.Databases[i]
		base := filepath.Join(tmpDir, `db`, fmt.Sprintf(`db_%d`, i))
		file, dumpErr := s.dumpDatabase(db.InstanceUuid, db.DbName, base)
		if dumpErr != nil {
			return ``, 0, fmt.Errorf(`备份关联库 %s 失败: %w`, db.InstanceName, dumpErr)
		}
		db.FileName = `db/` + filepath.Base(file)
	}
	// 清单回填库文件名后再落盘一次
	if err = writeManifest(manifest, tmpDir); err != nil {
		return ``, 0, err
	}
	if rec.Manifest, err = manifestJSON(manifest); err != nil {
		return ``, 0, err
	}
	// 整包（顶层平铺：manifest.json / app / mounts / db）
	finalPath := filepath.Join(backupRoot(), targetBackupDir(rec.TargetType, rec.TargetName), backupFileName(rec.TargetName))
	entries, err := listDirEntries(tmpDir)
	if err != nil {
		return ``, 0, err
	}
	if _, err = tarGzEntries(tmpDir, entries, finalPath); err != nil {
		return ``, 0, fmt.Errorf(`生成备份包失败: %w`, err)
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return ``, 0, err
	}
	return finalPath, info.Size(), nil
}

// dumpDatabase 调用数据库备份引擎 dump 到指定 base（自动补 .gz）。
func (s *Service) dumpDatabase(instanceUuid, dbName, fileBase string) (string, error) {
	return dbSvc().DumpToFile(instanceUuid, dbName, fileBase)
}

// manifestJSON 序列化清单（落备份记录用）。
func manifestJSON(m *AppManifest) (string, error) {
	data, err := jsonMarshal(m)
	if err != nil {
		return ``, err
	}
	return string(data), nil
}

// listDirEntries 列出目录的一级条目名（整包用）。
func listDirEntries(dir string) ([]string, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name())
	}
	return names, nil
}
