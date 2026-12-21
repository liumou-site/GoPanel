package service

import (
	"fmt"
	"path/filepath"
	"strings"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

func (s *StoreService) storeWorkRoot() string {
	return filepath.Join(`data`, `store`)
}

// BuildInstallPlan 生成安装计划：按应用类型分派——docker 渲染 compose 模板、
// 写入 env 变量（不执行）；binary 只做门禁校验与下载 / 解压 / systemd 注册的
// 确认信息（不落盘任何内容，执行时才下载）。
func (s *StoreService) BuildInstallPlan(app *storedata.App, req *StoreApplyRequest) (*StoreInstallPlan, error) {
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		return nil, err
	}
	// 部署类型：多类型应用由请求指定（Type 为空取主类型，兼容既有调用）
	typ, err := resolveStoreInstallType(spec, req.Type)
	if err != nil {
		return nil, err
	}
	req.Type = typ
	// Docker 应用必须有兼容的容器引擎；LXC 的系统容器语义无法跑 compose。
	if strings.Compare(typ, StoreTypeDocker) == 0 {
		if err := checkStoreDockerEngine(); err != nil {
			return nil, err
		}
	}
	// 二进制应用：不走 compose / 数据库 / 挂载链路
	if strings.Compare(typ, StoreTypeBinary) == 0 {
		return s.buildBinaryInstallPlan(app, spec, req)
	}
	// 原生包应用：由系统包管理器安装，包自带 systemd 单元
	if strings.Compare(typ, StoreTypePackage) == 0 {
		return s.buildPackageInstallPlan(app, spec, req)
	}
	// 数据库关联：只读解析与校验（dry-run 不创建任何资源）；
	// 一键更新沿用安装时已创建的关联，不重新解析（重新解析会生成新密码）
	var dbRes []*storeDatabaseResolve
	if !req.Upgrade {
		dbRes, err = s.resolveStoreDatabases(spec, req.Databases)
		if err != nil {
			return nil, err
		}
	}
	return s.buildInstallPlan(app, spec, req, dbRes)
}

// buildInstallPlan 安装计划构建主体（dbRes 为已解析的数据库关联，可为空）
func (s *StoreService) buildInstallPlan(app *storedata.App, spec *StoreAppSpec, req *StoreApplyRequest, dbRes []*storeDatabaseResolve) (*StoreInstallPlan, error) {
	if err := checkInstallGates(spec, req); err != nil {
		return nil, err
	}
	// 版本 / 变量 / AI 绑定与派生告警（推导细节见 store_install_inputs.go）
	inputs, err := resolveInstallInputs(app, spec, req, dbRes)
	if err != nil {
		return nil, err
	}
	version, vars, aiRes, warnings := inputs.version, inputs.vars, inputs.aiRes, inputs.warnings
	// 端口占用检查：升级沿用既有容器端口，不做冲突判定；新装 / 重装检查
	// 默认端口与向导改过的端口，冲突信息同时进入计划告警与 PortConflicts。
	var portConflicts []string
	if !req.Upgrade {
		portConflicts = storePortConflicts(app.Ident, resolveStorePortChecks(spec, req, vars))
		warnings = append(warnings, storePortConflictWarnings(portConflicts)...)
	}
	// 编排文件保留模板里的 ${VAR} 变量占位、不内联实际值：实际取值由同目录
	// 明文 .env 承载（docker compose 启动时自动读取项目目录 .env 完成插值），
	// 用户修改 .env 同名键即覆盖生效（改配置无需重装）。模板整体不做替换渲染，
	// 见 store_variables.go 的 StoreComposeTemplate 说明。
	compose := spec.Compose
	// 安装向导第二步允许手工编辑编排文件：一旦用户改过，以用户内容为准（不再套用模板渲染）
	edited := strings.Compare(strings.TrimSpace(req.ComposeOverride), ``) != 0
	if edited {
		compose = req.ComposeOverride
	}
	// 健康检查声明注入：渲染后按服务写入 healthcheck 段（模板自带的服务跳过）
	compose, warnings = applyHealthChecks(composeInject{compose: compose, spec: spec, vars: vars, edited: edited}, warnings)
	// 安装向导的网络选择：默认走引擎默认网络（剥离面板补写的 official 声明），
	// 选 gopanel-net 保持现状，选其它网络时以 external 声明接入全部服务
	networkSpec := *spec
	networkSpec.Networks = applyStoreNetworkChoice(spec.Networks, req.Network)
	// 自定义网络声明注入：渲染后写顶层 networks 段，并把固定 IP 落到对应服务
	compose, warnings = applyNetworkDecls(composeInject{compose: compose, spec: &networkSpec, vars: vars, edited: edited}, warnings)
	// 仓库键是完整 URL（含 ://），落盘前换算为安全目录段（冒号会破坏 Docker 卷规格）
	workDir := storeAppWorkDirOf(s.storeWorkRoot(), app)
	// 挂载配置：优先采用用户在安装向导中的确认结果（宿主机路径可改、可新增、可设属主/属组），
	// 未提交任何挂载（首次生成安装计划预览）时按 spec [[volumes]] 声明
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
		compose, warnings = applyVolumeInjection(compose, effectiveMounts, warnings)
	}
	// 安装向导删除端口行：把应用声明过、但用户已删除的映射从编排中移除，
	// 避免「界面删了、docker compose 仍发布端口」。手工编辑过编排时以用户内容为准；
	// 升级沿用既有编排，不重新裁剪。
	compose, warnings = applyStorePortInjection(compose, spec, req, warnings)
	// 挂载目录权限：声明了属主 / 属组的挂载由面板在安装前创建目录（mkdir -p）并调整属主
	mounts, skippedMounts := planStoreMounts(effectiveMounts, workDir)
	warnings = append(warnings, skippedMounts...)
	// 配置初始化：声明了 [volumes.sync] 且宿主机缺失内容的挂载，安装时从容器补齐
	// （容器创建后 docker compose cp，见 store_sync.go）。宿主机已有内容不覆盖。
	syncs, syncNotes := planStoreSyncs(effectiveMounts, workDir, storeMountOverrides(req.Mounts))
	warnings = append(warnings, syncNotes...)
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
	compose, warnings = applyExtraEnvInjection(compose, extraEnv, warnings)
	compose, warnings = applyHostGatewayInjection(compose, dbRes, warnings)
	// 用户勾选了同步开放防火墙的端口：解析为数值条目（${VAR} 按 .env 变量表插值），
	// 由安装执行的 ApplyStore 调 openStorePortsFirewall 放行（见 store_apply.go）
	firewallPorts := resolveStoreFirewallPorts(req.Ports, vars)
	if len(firewallPorts) > 0 {
		warnings = append(warnings, `安装后将为以下端口放行系统防火墙：`+
			storeFirewallPortsText(firewallPorts))
	}
	envContent, written := envfile.Merge(existing, vars)
	plan := &StoreInstallPlan{
		Ident:         app.Ident,
		Version:       storeInstallVersion(app.Version, version),
		Compose:       compose,
		EnvFile:       envPath,
		Vars:          vars,
		Warnings:      warnings,
		Mounts:        mounts,
		Syncs:         syncs,
		Edited:        !req.Upgrade && strings.Compare(strings.TrimSpace(req.ComposeOverride), ``) != 0,
		EnvContent:    envContent,
		ExampleFile:   filepath.Join(workDir, envfile.ExampleFileName),
		EnvWritten:    written,
		Permissions:   spec.Permissions.Ptr(),
		Offline:       req.Offline,
		PortConflicts: portConflicts,
	}
	for _, res := range dbRes {
		plan.Databases = append(plan.Databases, *res.link)
	}
	if aiRes != nil {
		plan.AI = aiRes.link
	}
	// 目录里已存在的非本次写入的键（手工补的仓库变量等）会在计划中提示，避免用户误以为被覆盖
	if custom := customEnvKeys(existing, vars); len(custom) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			`该应用目录 .env 已有 %d 个自定义变量（%s），本次安装只覆盖同名键，其余键与注释原样保留`,
			len(custom), strings.Join(custom, `, `)))
	}
	// 一键更新不在计划阶段落盘：必须先拉取镜像 / 下载归档成功，再写文件、动服务，
	// 避免下载或拉取失败时改动现有应用的 compose/.env。
	if req.Execute && !req.Upgrade {
		if err := s.writePlanFiles(plan, workDir); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// checkInstallGates 安装门禁：架构 / 渠道 / 特殊权限 / 必填项 / 自定义环境变量。
// dry-run 同样拦截（不创建任何资源，但口径一致）。
func checkInstallGates(spec *StoreAppSpec, req *StoreApplyRequest) error {
	if err := CheckStoreArch(spec); err != nil {
		return err
	}
	if err := CheckStoreChannel(spec, req.Channel); err != nil {
		return err
	}
	// 特殊权限门禁：应用声明了 [permissions]（host 网络 / 容器能力 / 宿主机系统文件
	// 挂载）时，安装前必须已在安装向导中阅读并确认，否则拒绝
	if spec.Permissions.Visible() && !req.PermissionsConfirmed {
		return fmt.Errorf(`该应用声明了特殊权限（host 网络 / 容器能力 / 系统文件挂载），请阅读安装向导中的权限说明并确认后再继续`)
	}
	customSet := storeCustomSet(req.CustomOptions)
	if err := CheckStoreRequired(spec, req.Values, customSet); err != nil {
		return err
	}
	return ValidateStoreExtraEnv(req.ExtraEnv, spec.Options)
}

// buildInstallVars 构建安装变量表：模板变量 + 渠道覆盖 + 数据库关联 + 自定义环境变量。
// version 为按 tag 安装时校验通过的开源版本 tag（空 = 沿用应用描述版本）。
//
// 渠道镜像的 tag 兜底改写不在这里做：改写会给调用方带回「是否改过」的标志，
// 由 resolveInstallInputs 统一处理并转成安装计划告警（见 store_channel_image_tag.go）。
func buildInstallVars(spec *StoreAppSpec, req *StoreApplyRequest, dbRes []*storeDatabaseResolve, version string) map[string]string {
	vars, _ := BuildStoreVars(spec, req.Values, nil)
	// 选定 tag 覆盖安装版本：compose 模板引用 ${STORE_APP_VERSION}、渠道镜像
	// 渲染（可引用 ${STORE_APP_VERSION}）都随之解析为该 tag
	if strings.Compare(version, ``) != 0 {
		vars[builtinStoreVarPrefix+`APP_VERSION`] = version
	}
	// 安装版本 == 镜像标签：历史描述里的独立标签参数被覆盖，不允许与所选版本分叉
	applyStoreImageTagVars(spec, vars, req.Channel, version)
	ApplyStoreChannelVars(spec, req.Channel, vars)
	// 数据库关联变量并入渲染（DB_HOST / DB_PORT / ... 按各组绑定的变量名）
	for _, res := range dbRes {
		for key, value := range res.vars {
			vars[key] = value
		}
	}
	// 自定义环境变量并入变量表：随 .env 落盘，compose 模板亦可用 ${VAR} 引用
	for _, item := range req.ExtraEnv {
		if strings.Compare(strings.TrimSpace(item.Name), ``) == 0 {
			continue
		}
		vars[item.Name] = item.Value
	}
	return vars
}

// applyHealthChecks 健康检查声明注入：渲染后按服务写入 healthcheck 段（模板自带的服务跳过），
// 运行状态探测据此感知容器健康，配合 depends_on 的 service_healthy 条件实现
// 「依赖服务健康后再启动」的多容器编排；手工编辑过的编排不再注入。
func applyHealthChecks(in composeInject, warnings []string) (string, []string) {
	if in.edited || len(in.spec.HealthChecks) == 0 {
		return in.compose, warnings
	}
	injected, hcWarnings, err := injectStoreHealthChecks(in.compose, renderStoreHealthChecks(in.spec.HealthChecks, in.vars))
	warnings = append(warnings, hcWarnings...)
	if err != nil {
		return in.compose, append(warnings, `健康检查注入编排文件失败（`+err.Error()+`），请检查编排文件语法`)
	}
	return injected, warnings
}

// applyVolumeInjection 把生效挂载注入编排文件 volumes，失败降级为仅创建目录并告警。
func applyVolumeInjection(compose string, mounts []StoreMount, warnings []string) (string, []string) {
	injected, err := injectStoreVolumes(compose, mounts)
	if err != nil {
		return compose, append(warnings, `挂载配置注入编排文件失败（`+err.Error()+
			`），宿主机目录仍会创建并调整属主，请检查编排文件 volumes`)
	}
	return injected, warnings
}

// applyExtraEnvInjection 自定义环境变量注入编排文件第一个服务的 environment
// （同名覆盖），无需模板显式引用即可进入容器；YAML 解析失败时降级为仅写 .env。
func applyExtraEnvInjection(compose string, extraEnv []StoreEnvVar, warnings []string) (string, []string) {
	if len(extraEnv) == 0 {
		return compose, warnings
	}
	injected, err := injectExtraEnv(compose, extraEnv)
	if err != nil {
		return compose, append(warnings, `自定义环境变量注入编排文件失败（`+err.Error()+`），已仅写入 .env`)
	}
	return injected, warnings
}

// applyHostGatewayInjection 关联本机容器 / 宿主机实例时连接地址为
// host.docker.internal：自动为编排文件补写 extra_hosts 的 host-gateway 映射
// （模板已声明的服务跳过）。
func applyHostGatewayInjection(
	compose string, dbRes []*storeDatabaseResolve, warnings []string,
) (string, []string) {
	if !storeNeedsHostGateway(dbRes) {
		return compose, warnings
	}
	mapped, err := ensureStoreExtraHosts(compose)
	if err != nil {
		return compose, append(warnings, `数据库连接映射注入失败（`+err.Error()+
			`），请手工为编排文件各服务添加 extra_hosts: ["`+storeDBGatewayMapping+`"]`)
	}
	return mapped, warnings
}

// composeInject 编排文件注入步骤的公共入参（编排内容 + 应用声明 + 变量表 + 是否手工编辑）。
type composeInject struct {
	compose string
	spec    *StoreAppSpec
	vars    map[string]string
	edited  bool
}
