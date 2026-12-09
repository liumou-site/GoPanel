// dir_backup.go 目录备份执行体：白名单校验 → 整目录打包（支持排除规则）→ 整包。
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// dirManifest 目录备份包元数据。
type dirManifest struct {
	Version   string   `json:"version"`    // 包格式版本
	Target    string   `json:"target"`     // 固定 backupdata.TargetDirectory
	Path      string   `json:"path"`       // 备份时的绝对路径
	Excludes  []string `json:"excludes"`   // 排除规则（相对路径段）
	CreatedAt int64    `json:"created_at"` // 备份时间
}

// buildDirectoryPackage 组装目录备份包（rec.TargetName 为白名单内绝对路径）。
func (s *Service) buildDirectoryPackage(rec *backupdata.BackupRecord) (string, int64, error) {
	target, err := validateDirTarget(rec.TargetName)
	if err != nil {
		return ``, 0, err
	}
	rec.TargetName = target
	manifest := &dirManifest{
		Version:   manifestVersion,
		Target:    backupdata.TargetDirectory,
		Path:      target,
		Excludes:  parseDirExcludes(rec.DetailName),
		CreatedAt: time.Now().Unix(),
	}
	tmpDir, err := os.MkdirTemp(backupTmpDir(), `dir-`)
	if err != nil {
		return ``, 0, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	if err = writeJSONFile(filepath.Join(tmpDir, `manifest.json`), manifest); err != nil {
		return ``, 0, err
	}
	// 目录内容整体打包（保留顶层目录名，恢复时可整目录换回）
	payload := filepath.Join(tmpDir, `dir`, `payload.tar.gz`)
	if _, err = tarGzDir(target, payload, manifest.Excludes...); err != nil {
		return ``, 0, fmt.Errorf(`打包目录失败: %w`, err)
	}
	if rec.Manifest, err = marshalJSONText(manifest); err != nil {
		return ``, 0, err
	}
	finalPath := filepath.Join(backupRoot(), targetBackupDir(rec.TargetType, rec.TargetName), backupFileName(filepath.Base(target)))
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

// parseDirExcludes 解析排除规则（逗号分隔；仅保留相对路径段，拒绝绝对路径与 ..）。
func parseDirExcludes(raw string) []string {
	if strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return nil
	}
	excludes := make([]string, 0, 4)
	for _, item := range strings.Split(raw, `,`) {
		item = strings.TrimSpace(item)
		if strings.Compare(item, ``) == 0 || strings.HasPrefix(item, `/`) || strings.HasPrefix(item, `\`) ||
			strings.Contains(item, `..`) {
			continue
		}
		excludes = append(excludes, strings.Trim(item, `/\`))
	}
	return excludes
}

// restoreDirectoryPackage 从备份包还原目录（原目录先挪走，失败可换回）。
// override 为跨路径还原目标（空 = 按包内原路径还原，仍受白名单约束）。
func (s *Service) restoreDirectoryPackage(rec *backupdata.BackupRecord, override string) error {
	tmpDir, err := os.MkdirTemp(backupTmpDir(), `dirrestore-`)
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
	manifest := &dirManifest{}
	if err = readJSONFile(filepath.Join(extractDir, `manifest.json`), manifest); err != nil { // #nosec G304 -- 解包目录内固定文件
		return ErrManifestInvalid
	}
	if strings.Compare(manifest.Target, backupdata.TargetDirectory) != 0 || strings.Compare(manifest.Path, ``) == 0 {
		return fmt.Errorf(`%w: 不是目录备份包`, ErrManifestInvalid)
	}
	// 还原目标：默认原路径，跨路径恢复时用 override。
	// 两者都来自包内清单 / 请求参数（不可信），一律先过白名单 —— 包里的
	// path 写成 /etc 时，这里就是唯一的拦截面（CWE-22）。
	target := manifest.Path
	if strings.Compare(override, ``) != 0 && strings.Compare(override, manifest.Path) != 0 {
		target = override
	}
	if target, err = validateDirRestoreTarget(target); err != nil {
		return err
	}
	payload := filepath.Join(extractDir, `dir`, `payload.tar.gz`) // #nosec G304 -- 包内固定路径
	if _, err = os.Stat(payload); err != nil {
		return ErrManifestInvalid
	}
	bakDir := target + `.bak-` + time.Now().Format(`150405`)
	if err = os.Rename(target, bakDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf(`原目录转移失败: %w`, err)
	}
	if err = os.MkdirAll(target, 0o750); err != nil {
		_ = os.Rename(bakDir, target)
		return err
	}
	if err = untarGz(payload, target); err != nil {
		// 失败回滚：还原原目录
		_ = os.RemoveAll(target)
		_ = os.Rename(bakDir, target)
		return fmt.Errorf(`还原目录内容失败: %w`, err)
	}
	_ = os.RemoveAll(bakDir)
	return nil
}
