// store_artifact_upgrade.go runner-go 产物部署渠道的二进制 / 原生包升级：
// 下载产物到离线归档目录并走既有的离线升级任务链路（不依赖应用商店描述中的下载地址）。
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
)

const maxStoreArtifactBytes = int64(2) << 30

// UpgradeStoreFromArtifact 下载 runner-go 部署任务下发的产物并更新已安装应用。
// 支持 binary（tar.gz）与 package（deb / rpm），返回任务 ID 与应用显示名。
func (s *StoreService) UpgradeStoreFromArtifact(p *storedata.StoreArtifactUpgradeParams) (taskID, appName string, err error) {
	ident := strings.ToLower(strings.TrimSpace(p.Ident))
	if len(ident) == 0 {
		return ``, ``, fmt.Errorf(`缺少部署端应用标识`)
	}
	var (
		installed *storedata.Installed
		appType   string
		fromVer   string
	)
	defer func() {
		if err != nil {
			recordStoreUpdateFailure(&storedata.StoreUpdateFailureParams{
				Installed: installed, Type: appType, FromVersion: fromVer, ToVersion: p.Version,
				Trigger: storedata.UpdateTriggerRunnerDeploy, Operator: p.Operator, Message: err.Error(),
			})
		}
	}()
	installed, err = storeinstalledrepo.New().GetBy(&storedata.InstalledQueryRequest{Ident: &ident})
	if err != nil || installed == nil {
		return ``, ``, fmt.Errorf(`未找到已安装应用 %s，无法执行产物升级`, ident)
	}
	appType = strings.TrimSpace(installed.Type)
	fromVer = strings.TrimSpace(installed.Version)
	if strings.Compare(installed.Status, taskdata.InstallTaskRunning) == 0 {
		return ``, ``, fmt.Errorf(`应用 %s 已有安装 / 更新任务在执行，请等待完成后再更新`, installed.Ident)
	}
	app, err := s.storeUpgradeApp(installed)
	if err != nil {
		return ``, ``, err
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return ``, ``, fmt.Errorf(`应用描述解析失败: %w`, err)
	}
	typ := storeVersionSourceType(app, spec, installed)
	appType = typ
	if strings.Compare(typ, StoreTypeBinary) != 0 && strings.Compare(typ, StoreTypePackage) != 0 {
		return ``, ``, fmt.Errorf(`应用 %s 类型为 %s，不支持二进制 / 原生包产物升级`, installed.Ident, typ)
	}
	cleanURL, err := validateStoreArtifactURL(p.ArtifactURL)
	if err != nil {
		return ``, ``, err
	}
	targetName, err := storeArtifactArchiveName(typ, spec, p.ArtifactName, cleanURL)
	if err != nil {
		return ``, ``, err
	}
	pkgDir := s.storeOfflinePkgDir(installed.Ident)
	if err := os.MkdirAll(pkgDir, 0o750); err != nil {
		return ``, ``, fmt.Errorf(`创建离线归档目录失败: %w`, err)
	}
	if err := downloadStoreArtifact(cleanURL, filepath.Join(pkgDir, targetName), p.SHA256); err != nil {
		return ``, ``, err
	}
	storeOfflineRemoveSiblingArchives(pkgDir, targetName)
	targetVersion := strings.TrimSpace(p.Version)
	if len(targetVersion) == 0 {
		targetVersion = strings.TrimSpace(installed.Version)
	}
	if len(targetVersion) == 0 {
		targetVersion = app.Version
	}
	values := storeUpgradeValues(spec, installed)
	req := &StoreApplyRequest{
		Ident: app.Ident, Type: typ, Channel: app.Channel, Version: targetVersion,
		Values: values, CustomOptions: storeUpgradeCustomOptions(spec, values),
		AIAccountUuid: installed.AIAccountUuid, AIModel: installed.AIModel,
		AutoStart: storeInstalledRunning(installed, typ), Execute: true,
		PermissionsConfirmed: true, InstalledBy: p.Operator, Upgrade: true, Offline: true,
	}
	taskID, err = s.ApplyStoreTask(app, req)
	if err != nil {
		return ``, ``, err
	}
	recordStoreUpdateStart(&storedata.StoreUpdateStartParams{
		Installed: installed, Type: typ, FromVersion: fromVer, ToVersion: targetVersion,
		Trigger: storedata.UpdateTriggerRunnerDeploy, Operator: p.Operator, TaskID: taskID,
	})
	name := strings.TrimSpace(installed.AppName)
	if len(name) == 0 {
		name = installed.Ident
	}
	return taskID, name, nil
}

func validateStoreArtifactURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 {
		return ``, fmt.Errorf(`部署任务未携带产物下载地址`)
	}
	parsed, err := url.Parse(raw)
	if err != nil || len(parsed.Host) == 0 || (parsed.Scheme != `http` && parsed.Scheme != `https`) {
		return ``, fmt.Errorf(`产物下载地址无效: %s`, raw)
	}
	return parsed.String(), nil
}

func storeArtifactArchiveName(typ string, spec *StoreAppSpec, artifactName, rawURL string) (string, error) {
	name := strings.TrimSpace(artifactName)
	if len(name) == 0 {
		if parsed, err := url.Parse(rawURL); err == nil {
			name = filepath.Base(parsed.Path)
		}
	}
	lower := strings.ToLower(name)
	if strings.Compare(typ, StoreTypeBinary) == 0 {
		if !strings.HasSuffix(lower, `.tar.gz`) && !strings.HasSuffix(lower, `.tgz`) {
			return ``, fmt.Errorf(`二进制部署产物需为 tar.gz 归档: %s`, name)
		}
		return storeOfflineBinaryArchiveName, nil
	}
	if spec.Package == nil {
		return ``, fmt.Errorf(`应用缺少 [package] 描述段`)
	}
	format, err := storePackageSelectFormat(spec.Package.Types)
	if err != nil {
		return ``, err
	}
	if strings.HasSuffix(lower, `.deb`) && strings.Compare(format, PackageFormatDeb) != 0 {
		return ``, fmt.Errorf(`产物为 deb 安装包，但当前主机选择的包格式为 %s`, format)
	}
	if strings.HasSuffix(lower, `.rpm`) && strings.Compare(format, PackageFormatRpm) != 0 {
		return ``, fmt.Errorf(`产物为 rpm 安装包，但当前主机选择的包格式为 %s`, format)
	}
	if strings.Compare(format, PackageFormatRpm) == 0 {
		return storeOfflinePackageRpmName, nil
	}
	return storeOfflinePackageDebName, nil
}

func downloadStoreArtifact(rawURL, target, expectedSHA string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf(`创建产物下载请求失败: %w`, err)
	}
	req.Header.Set(`User-Agent`, `GoPanel-Artifact-Update`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf(`下载部署产物失败: %w`, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf(`下载部署产物失败: HTTP %d`, resp.StatusCode)
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, `.artifact-*.tmp`)
	if err != nil {
		return fmt.Errorf(`创建产物临时文件失败: %w`, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, maxStoreArtifactBytes+1))
	if copyErr != nil {
		return fmt.Errorf(`写入部署产物失败: %w`, copyErr)
	}
	if written > maxStoreArtifactBytes {
		return fmt.Errorf(`部署产物超过大小上限`)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf(`关闭产物临时文件失败: %w`, err)
	}
	if expected := strings.ToLower(strings.TrimSpace(expectedSHA)); len(expected) != 0 {
		actual := hex.EncodeToString(hasher.Sum(nil))
		if strings.Compare(actual, expected) != 0 {
			return fmt.Errorf(`部署产物校验失败：SHA256 不匹配（期望 %s，实际 %s）`, expected, actual)
		}
	}
	// #nosec G302 -- 部署产物需可被后续安装流程读取，不含敏感信息。
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf(`设置产物文件权限失败: %w`, err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf(`落盘部署产物失败: %w`, err)
	}
	return nil
}
