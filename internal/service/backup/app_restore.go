// app_restore.go 应用恢复：校验 → 回滚快照 → 停服 → 换目录 → 还原库 → 启动。
//
// 安全链（参考 1Panel AppRecover）：
//  1. 记录必须 success，包内 manifest 归属必须与目标应用一致；
//  2. 恢复前对当前状态打回滚快照（data/backup/tmp/rollback/）；
//  3. 失败时目录换回快照，无论成败都尝试重新启动应用。
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/pkg/pathguard"
)

// restoreAppPackage 执行应用恢复（rec 为备份记录）。
func (s *Service) restoreAppPackage(rec *backupdata.BackupRecord) error {
	app, err := s.resolveApp(rec.TargetId)
	if err != nil {
		return fmt.Errorf(`目标应用不存在（可能已卸载）: %w`, err)
	}
	tmpDir, err := os.MkdirTemp(backupTmpDir(), `restore-`)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	// 1. 取包并解包（远端账号先下载到本地缓存）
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

	// 2. 清单归属与完整性校验
	manifest, err := readAppManifest(extractDir)
	if err != nil {
		return err
	}
	if err = manifest.validateAgainst(app.Ident); err != nil {
		return err
	}
	if err = requireFile(extractDir, `app/workdir.tar.gz`); err != nil {
		return err
	}

	// 3. 回滚快照（当前工作目录整体入档）
	snapshot, err := s.snapshotWorkDir(app)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(snapshot) }()

	// 4. 停服 → 换目录 → 恢复库 → 启动（失败回滚目录）
	_, _ = storeSvc().PowerStore(app.Id, `stop`)
	appDir := appWorkDirAbs(app)
	bakDir := appDir + `.bak-` + time.Now().Format(`150405`)
	swapErr := swapWorkDir(appDir, filepath.Join(extractDir, `app`, `workdir.tar.gz`), bakDir)
	if swapErr == nil {
		swapErr = s.restoreManifestDatabases(manifest, extractDir)
	}
	if swapErr != nil {
		// 回滚：换回快照内容
		_ = restoreFromSnapshot(appDir, snapshot, bakDir)
		_, _ = storeSvc().PowerStore(app.Id, `start`)
		return fmt.Errorf(`恢复失败（已回滚目录）: %w`, swapErr)
	}
	_, _ = storeSvc().PowerStore(app.Id, `start`)
	return nil
}

// restoreManifestDatabases 还原包内关联库（单库失败记录返回错误）。
func (s *Service) restoreManifestDatabases(manifest *AppManifest, extractDir string) error {
	for i := range manifest.Databases {
		db := &manifest.Databases[i]
		if strings.Compare(db.FileName, ``) == 0 {
			continue
		}
		// db.FileName 来自包内清单（不可信输入）：限制在解包目录内，
		// 否则 `../../etc/shadow` 能被当成「库备份」喂给数据库还原。
		file, err := pathguard.ResolveExisting(extractDir, db.FileName)
		if err != nil {
			return fmt.Errorf(`包内库文件路径非法 %s: %w`, db.FileName, err)
		}
		if _, err := os.Stat(file); err != nil {
			return fmt.Errorf(`包内缺少库备份 %s`, db.FileName)
		}
		if err := dbSvc().RecoverFromFile(db.InstanceUuid, db.DbName, file); err != nil {
			return fmt.Errorf(`还原库 %s 失败: %w`, db.InstanceName, err)
		}
	}
	return nil
}

// snapshotWorkDir 把当前应用工作目录打包为回滚快照，返回快照路径。
func (s *Service) snapshotWorkDir(app *storedata.Installed) (string, error) {
	dir := filepath.Join(backupTmpDir(), `rollback`)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return ``, err
	}
	name := fmt.Sprintf(`%s_%s.tar.gz`, safeDirName(app.Ident), time.Now().Format(`20060102150405`))
	return tarGzDir(appWorkDirAbs(app), filepath.Join(dir, name))
}

// swapWorkDir 用备份包内容替换工作目录（旧目录移到 bakDir，失败可换回）。
func swapWorkDir(appDir, workPkg, bakDir string) error {
	if err := os.Rename(appDir, bakDir); err != nil {
		return fmt.Errorf(`原目录转移失败: %w`, err)
	}
	if err := os.MkdirAll(appDir, 0o750); err != nil {
		_ = os.Rename(bakDir, appDir)
		return err
	}
	if err := untarGz(workPkg, appDir); err != nil {
		_ = os.RemoveAll(appDir)
		_ = os.Rename(bakDir, appDir)
		return err
	}
	_ = os.RemoveAll(bakDir)
	return nil
}

// restoreFromSnapshot 恢复失败时用快照还原工作目录。
func restoreFromSnapshot(appDir, snapshot, bakDir string) error {
	if _, err := os.Stat(bakDir); err != nil {
		return err // 原目录还在 appDir（未发生换目录），无需回滚
	}
	_ = os.RemoveAll(appDir)
	if err := os.Rename(bakDir, appDir); err != nil {
		return err
	}
	// 快照内容补回（换目录已成功、库还原失败的场景：目录内容仍是备份包的）
	return untarGz(snapshot, appDir)
}
