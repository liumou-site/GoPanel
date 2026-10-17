// store_binary_plan.go 二进制类型应用（type = binary）的安装计划构建。
// docker 类型的计划渲染见 store_install.go（buildInstallPlan）；二进制类型
// 不走 compose / .env / 挂载链路，计划只做门禁校验 + 下载 / 解压 / systemd
// 注册的确认信息（Binary 段），实际执行见 store_binary.go 与 store_task.go。
package service

import (
	"fmt"
	"path/filepath"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/service/envfile"
)

// buildBinaryInstallPlan 构建二进制应用的安装计划（dry-run 与任务步骤共用）。
// 复用的门禁：架构 / 渠道 / 必填参数 / 自定义环境变量（与 docker 类型同口径）；
// 不涉及的环节：compose 渲染、挂载目录、数据库关联、配置初始化。
func (s *StoreService) buildBinaryInstallPlan(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest) (*StoreInstallPlan, error) {
	typ, err := resolveStoreInstallType(spec, req.Type)
	if err != nil {
		return nil, err
	}
	if typ != StoreTypeBinary {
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
	vars := buildInstallVars(spec, req, nil)
	envContent, _ := envfile.Merge(existing, vars)
	plan := &StoreInstallPlan{
		Ident:      app.Ident,
		Version:    app.Version,
		Compose:    ``,
		EnvFile:    envPath,
		Vars:       vars,
		Warnings:   []string{`二进制应用由 systemd 管理：安装将下载 .tar.gz 归档并注册 gopanel-` + safeStoreUnitName(app.Ident) + ` 服务，卸载与启停均走 systemctl`},
		EnvContent: envContent,
		Binary: &StoreBinaryPlan{
			URL:        spec.Binary.URL,
			BinaryPath: spec.Binary.BinaryPath,
			Symlink:    spec.Binary.Symlink,
			Unit:       spec.Binary.Unit,
			UnitFile:   storeBinaryUnitFile(app.Ident),
			WorkDir:    absStorePath(workDir),
		},
	}
	if spec.Binary.Symlink {
		plan.Warnings = append(plan.Warnings, `将把可执行文件软链接到 /usr/local/bin，可在命令行直接调用`)
	}
	return plan, nil
}
