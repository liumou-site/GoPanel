// store_binary_plan.go 二进制类型应用（type = binary）的安装计划构建。
// docker 类型的计划渲染见 store_install.go（buildInstallPlan）；二进制类型
// 不走 compose / .env / 挂载链路，计划只做门禁校验 + 下载 / 解压 / systemd
// 注册的确认信息（Binary 段），实际执行见 store_binary.go 与 store_task.go。
package service

import (
	"fmt"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

// buildBinaryInstallPlan 构建二进制应用的安装计划（dry-run 与任务步骤共用）。
// 复用的门禁：架构 / 渠道 / 必填参数 / 自定义环境变量（与 docker 类型同口径）；
// 不涉及的环节：compose 渲染、挂载目录、数据库关联、配置初始化。
func (s *StoreService) buildBinaryInstallPlan(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (*StoreInstallPlan, error) {
	typ, err := resolveStoreInstallType(spec, req.Type)
	if err != nil {
		return nil, err
	}
	if strings.Compare(typ, StoreTypeBinary) != 0 {
		return nil, fmt.Errorf(`应用 %s 本次安装类型 %s 不是二进制，无法生成二进制安装计划`, app.Ident, typ)
	}
	if spec.Binary == nil {
		return nil, fmt.Errorf(`应用 %s 声明了 binary 类型但缺少 [binary] 描述段`, app.Ident)
	}
	if err := CheckStoreArch(spec); err != nil {
		return nil, err
	}
	if err := CheckStoreChannel(spec, req.Channel); err != nil {
		return nil, err
	}
	customSet := storeCustomSet(req.CustomOptions)
	if err := CheckStoreRequired(spec, req.Values, customSet); err != nil {
		return nil, err
	}
	if err := ValidateStoreExtraEnv(req.ExtraEnv, spec.Options); err != nil {
		return nil, err
	}
	// 环境变量同样以 .env 明文落盘（供 unit 的 EnvironmentFile 或手工查看），
	// 与 docker 类型保持统一规范；unit 内是否引用由应用描述决定。
	workDir := storeAppWorkDirOf(s.storeWorkRoot(), app)
	envPath := filepath.Join(workDir, envfile.FileName)
	existing, err := envfile.Read(envPath)
	if err != nil {
		return nil, err
	}
	// 安装版本：请求携带 version 时校验命中；未携带时优先平台最新 tag，
	// 平台不可用回退应用注册版本（告警随计划返回，不阻断安装）
	version, versionWarnings, verr := resolveStoreAppVersion(app, spec, req)
	if verr != nil {
		return nil, verr
	}
	vars := buildInstallVars(spec, req, nil, version)
	envContent, _ := envfile.Merge(existing, vars)
	// ${ARCH} 占位符按主机架构解析：计划是 dry-run 预览与任务执行的共同数据源，
	// 在这里解析一处即覆盖两路（任务日志与落盘单元引用的都是解析后的值）。
	// 用了占位符却没声明 arch 列表时提示补声明 —— 没有架构门禁兜底，
	// 未发布归档的架构上安装会以「下载 404」收场，而日志里看不出原因。
	// 版本占位符（${STORE_APP_VERSION}）同样在计划里解析：与 ${ARCH} 一样
	// 只改安装计划，描述原文保持模板。
	binaryURL := storeBinaryResolveArch(storeBinaryResolveVersion(spec.Binary.URL, spec.Version, version))
	binaryPath := storeBinaryResolveArch(storeBinaryResolveVersion(spec.Binary.BinaryPath, spec.Version, version))
	warnings := append(versionWarnings,
		`二进制应用由 systemd 管理：安装将下载 .tar.gz 归档并注册 gopanel-`+safeStoreUnitName(app.Ident)+
			` 服务，卸载与启停均走 systemctl`)
	// 端口占用检查：二进制应用由 systemd 直接监听宿主机端口，冲突同样在启动时
	// 才暴露，安装前先判定并随计划告警（安装任务据此中止）。本应用服务正在
	// 运行时（重装）端口由自身持有，沿用即可，不做阻断。
	var portConflicts []string
	if checks := resolveStorePortChecks(spec, req, vars); !req.Upgrade && len(checks) > 0 &&
		strings.Compare(storeSystemdActive(safeStoreUnitName(app.Ident)), `running`) != 0 {
		portConflicts = storePortConflicts(app.Ident, checks)
		warnings = append(warnings, storePortConflictWarnings(portConflicts)...)
	}
	// 商店描述 version 落后于上游发布时，下载地址里写死的版本已按选定 tag 改写；
	// 提示作者更新描述，避免下次安装又落回旧版本或产生告警噪音。
	if strings.Compare(version, ``) != 0 && strings.Compare(spec.Version, ``) != 0 && strings.Compare(spec.Version, version) != 0 &&
		strings.Contains(spec.Binary.URL+spec.Binary.BinaryPath, strings.TrimPrefix(spec.Version, `v`)) {
		warnings = append(warnings, `商店描述的下载地址仍指向 `+spec.Version+`（本次已按选定 tag `+version+
			` 对齐）：`+binaryURL+`；建议上游更新应用描述后同步商店`)
	}
	if req.Offline {
		warnings = append(warnings, `离线安装：将直接解压上传的离线安装包（配置中 [binary] url 不参与本次安装），无需访问外网`)
	}
	if strings.Contains(spec.Binary.URL+spec.Binary.BinaryPath, `${ARCH}`) && len(spec.Arch) == 0 {
		warnings = append(warnings, `二进制地址使用了 ${ARCH} 占位符但未声明 arch 列表：未发布对应架构归档的主机上安装会因下载 404 失败，建议在描述里声明 arch = ["amd64", "arm64"] 等支持的架构`)
	}
	plan := &StoreInstallPlan{
		Ident:         app.Ident,
		Version:       storeInstallVersion(app.Version, version),
		Compose:       ``,
		EnvFile:       envPath,
		Vars:          vars,
		Warnings:      warnings,
		EnvContent:    envContent,
		Offline:       req.Offline,
		PortConflicts: portConflicts,
		Binary: &StoreBinaryPlan{
			URL:        binaryURL,
			BinaryPath: binaryPath,
			Symlink:    spec.Binary.Symlink,
			Unit:       spec.Binary.Unit,
			UnitFile:   storeBinaryUnitFile(app.Ident),
			WorkDir:    absStorePath(workDir),
			Offline:    req.Offline,
		},
	}
	if spec.Binary.Symlink {
		plan.Warnings = append(plan.Warnings, `将把可执行文件软链接到 /usr/local/bin，可在命令行直接调用`)
	}
	return plan, nil
}
