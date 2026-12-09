// store_package_plan.go 原生包应用的安装计划（dry-run 与任务执行共用）。
// 与 binary 计划同口径的门禁：架构 / 渠道 / 必填参数 / 额外环境变量；
// 额外按 types 与本机包管理器交集选定安装格式，并解析下载地址占位符。
package service

import (
	"fmt"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// buildPackageInstallPlan 构建原生包应用的安装计划。
func (s *StoreService) buildPackageInstallPlan(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (*StoreInstallPlan, error) {
	typ, err := resolveStoreInstallType(spec, req.Type)
	if err != nil {
		return nil, err
	}
	if strings.Compare(typ, StoreTypePackage) != 0 {
		return nil, fmt.Errorf(`应用 %s 本次安装类型 %s 不是原生包，无法生成安装包计划`, app.Ident, typ)
	}
	if spec.Package == nil {
		return nil, fmt.Errorf(`应用 %s 声明了 package 类型但缺少 [package] 描述段`, app.Ident)
	}
	if err := CheckStoreArch(spec); err != nil {
		return nil, err
	}
	if err := CheckStoreChannel(spec, req.Channel); err != nil {
		return nil, err
	}
	if err := CheckStoreRequired(spec, req.Values, storeCustomSet(req.CustomOptions)); err != nil {
		return nil, err
	}
	if err := ValidateStoreExtraEnv(req.ExtraEnv, spec.Options); err != nil {
		return nil, err
	}
	format, err := storePackageSelectFormat(spec.Package.Types)
	if err != nil {
		return nil, err
	}
	version, versionWarnings, err := resolveStoreAppVersion(app, spec, req)
	if err != nil {
		return nil, err
	}
	workDir := storeAppWorkDirOf(s.storeWorkRoot(), app)
	envPath := filepath.Join(workDir, envfile.FileName)
	existing, err := envfile.Read(envPath)
	if err != nil {
		return nil, err
	}
	vars := buildInstallVars(spec, req, nil, version)
	envContent, _ := envfile.Merge(existing, vars)
	rawURL := spec.Package.DebURL
	if strings.Compare(format, PackageFormatRpm) == 0 {
		rawURL = spec.Package.RPMURL
	}
	downloadURL := storePackageResolveArch(storePackageResolveVersion(rawURL, spec.Version, version))
	warnings := append(versionWarnings,
		`原生包应用由系统包管理器安装（不解析、不补装依赖）：仅支持除系统基础库外无外部依赖的自包含安装包，依赖缺失会安装失败`,
		fmt.Sprintf(`包格式 %s：安装 %s，服务由包自带的 systemd 单元 %s 管理`,
			format, spec.Package.Name, spec.Package.Service+`.service`),
	)
	var portConflicts []string
	if checks := resolveStorePortChecks(spec, req, vars); !req.Upgrade &&
		strings.Compare(storeSystemdActive(spec.Package.Service), `running`) != 0 {
		portConflicts = storePortConflicts(app.Ident, checks)
		warnings = append(warnings, storePortConflictWarnings(portConflicts)...)
	}
	if req.Offline {
		warnings = append(warnings, `离线安装：将直接使用上传的安装包（不联网下载）`)
	}
	return &StoreInstallPlan{
		Ident:         app.Ident,
		Version:       storeInstallVersion(app.Version, version),
		Compose:       ``,
		EnvFile:       envPath,
		Vars:          vars,
		Warnings:      warnings,
		EnvContent:    envContent,
		Offline:       req.Offline,
		PortConflicts: portConflicts,
		Package: &StorePackagePlan{
			Format:      format,
			Name:        spec.Package.Name,
			Service:     spec.Package.Service,
			URL:         downloadURL,
			PackageFile: storePackageFile(format),
			Manager:     storePackageManager(format),
			Version:     version,
			WorkDir:     absStorePath(workDir),
		},
	}, nil
}
