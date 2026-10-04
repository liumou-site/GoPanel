package service

import (
	"fmt"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
	"cnb.cool/liumou.site/GoPanel/internal/service/envfile"
)

func (s *StoreService) storeWorkRoot() string {
	return filepath.Join(`data`, `store`)
}

// BuildInstallPlan 生成安装计划：渲染 compose 模板、写入 env 变量（不执行）
func (s *StoreService) BuildInstallPlan(app *storedata.App, req *StoreApplyRequest) (*StoreInstallPlan, error) {
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, err
	}
	// 数据库关联：只读解析与校验（dry-run 不创建任何资源）
	dbRes, err := s.resolveStoreDatabases(spec, req.Databases)
	if err != nil {
		return nil, err
	}
	return s.buildInstallPlan(app, spec, req, dbRes)
}

// buildInstallPlan 安装计划构建主体（dbRes 为已解析的数据库关联，可为空）
func (s *StoreService) buildInstallPlan(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest, dbRes []*storeDatabaseResolve) (*StoreInstallPlan, error) {
	// 安装门禁：主机架构不受支持 / 渠道非法时直接拒绝（dry-run 同样拦截）
	if err := CheckStoreArch(spec); err != nil {
		return nil, err
	}
	if err := CheckStoreChannel(spec, req.Channel); err != nil {
		return nil, err
	}
	// 特殊权限门禁：应用声明了 [permissions]（host 网络 / 容器能力 / 宿主机系统文件
	// 挂载）时，安装前必须已在安装向导中阅读并确认，否则拒绝（dry-run 同样拦截）
	if spec.Permissions.Visible() && !req.PermissionsConfirmed {
		return nil, fmt.Errorf(`该应用声明了特殊权限（host 网络 / 容器能力 / 系统文件挂载），请阅读安装向导中的权限说明并确认后再继续`)
	}
	customSet := storeCustomSet(req.CustomOptions)
	if err := CheckStoreRequired(spec, req.Values, customSet); err != nil {
		return nil, err
	}
	if err := ValidateStoreExtraEnv(req.ExtraEnv, spec.Options); err != nil {
		return nil, err
	}
	warnings := []string{}
	if spec.Compose == `` {
		warnings = append(warnings, `该应用未提供 compose 模板，安装后需手动补充编排文件`)
	}
	vars, _ := BuildStoreVars(spec, req.Values, nil)
	ApplyStoreChannelVars(spec, req.Channel, vars)
	// 数据库关联变量并入渲染（DB_HOST / DB_PORT / ... 按各组绑定的变量名）
	for _, res := range dbRes {
		for key, value := range res.vars {
			vars[key] = value
		}
	}
	// 自定义环境变量并入变量表：随 .env 落盘，compose 模板亦可用 ${VAR} 引用
	for _, item := range req.ExtraEnv {
		if strings.TrimSpace(item.Name) == `` {
			continue
		}
		vars[item.Name] = item.Value
	}
	// 编排文件保留模板里的 ${VAR} 变量占位、不内联实际值：实际取值由同目录
	// 明文 .env 承载（docker compose 启动时自动读取项目目录 .env 完成插值），
	// 用户修改 .env 同名键即覆盖生效（改配置无需重装）。模板整体不做替换渲染，
	// 见 store_variables.go 的 StoreComposeTemplate 说明。
	compose := spec.Compose
	// 安装向导第二步允许手工编辑编排文件：一旦用户改过，以用户内容为准（不再套用模板渲染）
	edited := strings.TrimSpace(req.ComposeOverride) != ``
	if edited {
		compose = req.ComposeOverride
	}
	// 健康检查声明注入：渲染后按服务写入 healthcheck 段（模板自带的服务跳过），
	// 运行状态探测据此感知容器健康，配合 depends_on 的 service_healthy 条件
	// 实现「依赖服务健康后再启动」的多容器编排；手工编辑过的编排不再注入
	if !edited && len(spec.HealthChecks) > 0 {
		injected, hcWarnings, injectErr := injectStoreHealthChecks(compose, renderStoreHealthChecks(spec.HealthChecks, vars))
		warnings = append(warnings, hcWarnings...)
		if injectErr != nil {
			warnings = append(warnings, `健康检查注入编排文件失败（`+injectErr.Error()+`），请检查编排文件语法`)
		} else {
			compose = injected
		}
	}
	// 仓库键是完整 URL（含 ://），落盘前换算为安全目录段（冒号会破坏 Docker 卷规格）
	workDir := storeAppWorkDirOf(s.storeWorkRoot(), app)
	// 挂载配置：优先采用用户在安装向导中的确认结果（宿主机路径可改、可新增、可设属主/属组），
	// 未提交任何挂载时回退到 spec [[volumes]] 声明
	effectiveMounts, mountWarnings, err := effectiveStoreMounts(spec, req.Mounts)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, mountWarnings...)
	// 用户提交的挂载与 spec 声明有出入（宿主机路径 / 只读标记 / 条目集合），
	// 或生效挂载中存在只读声明（需要把模板卷条目改写为只读）且未手工编辑
	// 编排文件：把挂载配置同步注入 compose volumes，保证「改了什么就挂载什么」；
	// 解析失败降级为仅创建目录并给出告警
	if !edited && (storeMountsChanged(spec.Volumes, effectiveMounts) || storeMountsReadOnly(effectiveMounts)) {
		injected, injectErr := injectStoreVolumes(compose, effectiveMounts)
		if injectErr != nil {
			warnings = append(warnings, `挂载配置注入编排文件失败（`+injectErr.Error()+
				`），宿主机目录仍会创建并调整属主，请检查编排文件 volumes`)
		} else {
			compose = injected
		}
	}
	// 挂载目录权限：声明了属主 / 属组的挂载由面板在安装前创建目录（mkdir -p）并调整属主
	mounts, skippedMounts := planStoreMounts(effectiveMounts, workDir)
	warnings = append(warnings, skippedMounts...)
	envPath := filepath.Join(workDir, envfile.FileName)
	// 统一规范：.env 为明文合并落盘，手工添加的键与注释一律保留
	existing, err := envfile.Read(envPath)
	if err != nil {
		return nil, err
	}
	// 注入编排的自定义环境变量 = 本次填写 + .env 中的历史自定义键
	// （重装/升级时 compose 会按模板重新渲染，历史键随 .env 保留并在此重新注入，避免丢失）
	extraEnv := make([]StoreEnvVar, 0, len(req.ExtraEnv))
	extraEnv = append(extraEnv, req.ExtraEnv...)
	for _, key := range envfile.Keys(existing) {
		if _, declared := vars[key]; declared {
			continue
		}
		if value, ok := envfile.Lookup(existing, key); ok {
			extraEnv = append(extraEnv, StoreEnvVar{Name: key, Value: value})
		}
	}
	// 自定义环境变量注入编排文件第一个服务的 environment（同名覆盖），
	// 无需模板显式引用即可进入容器；YAML 解析失败时降级为仅写 .env
	if len(extraEnv) > 0 {
		injected, injectErr := injectExtraEnv(compose, extraEnv)
		if injectErr != nil {
			warnings = append(warnings, `自定义环境变量注入编排文件失败（`+injectErr.Error()+`），已仅写入 .env`)
		} else {
			compose = injected
		}
	}
	// 关联本机容器 / 宿主机实例时连接地址为 host.docker.internal：
	// 自动为编排文件补写 extra_hosts 的 host-gateway 映射（模板已声明的服务跳过）
	if storeNeedsHostGateway(dbRes) {
		mapped, mapErr := ensureStoreExtraHosts(compose)
		if mapErr != nil {
			warnings = append(warnings, `数据库连接映射注入失败（`+mapErr.Error()+
				`），请手工为编排文件各服务添加 extra_hosts: ["`+storeDBGatewayMapping+`"]`)
		} else {
			compose = mapped
		}
	}
	// 用户勾选了同步开放防火墙的端口：解析为数值条目（${VAR} 按 .env 变量表插值），
	// 由安装执行的 ApplyStore 调 openStorePortsFirewall 放行（见 store_apply.go）
	firewallPorts := resolveStoreFirewallPorts(req.Ports, vars)
	if len(firewallPorts) > 0 {
		warnings = append(warnings, `安装后将为以下端口放行系统防火墙：`+
			storeFirewallPortsText(firewallPorts))
	}
	envContent, written := envfile.Merge(existing, vars)
	plan := &StoreInstallPlan{
		Ident:       app.Ident,
		Version:     app.Version,
		Compose:     compose,
		EnvFile:     envPath,
		Vars:        vars,
		Warnings:    warnings,
		Mounts:      mounts,
		Edited:      strings.TrimSpace(req.ComposeOverride) != ``,
		EnvContent:  envContent,
		ExampleFile: filepath.Join(workDir, envfile.ExampleFileName),
		EnvWritten:  written,
		Permissions: spec.Permissions.Ptr(),
	}
	for _, res := range dbRes {
		plan.Databases = append(plan.Databases, *res.link)
	}
	// 目录里已存在的非本次写入的键（手工补的仓库变量等）会在计划中提示，避免用户误以为被覆盖
	if custom := customEnvKeys(existing, vars); len(custom) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			`该应用目录 .env 已有 %d 个自定义变量（%s），本次安装只覆盖同名键，其余键与注释原样保留`,
			len(custom), strings.Join(custom, `, `)))
	}
	if req.Execute {
		if err := s.writePlanFiles(plan, workDir); err != nil {
			return nil, err
		}
	}
	return plan, nil
}
