// store_task_steps.go 商店安装任务的步骤实现（自 store_task.go 拆分）：
// 校验渲染、落盘、预拉取、挂载、防火墙、数据库、配置初始化、启动、上游与登记。
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// taskStepPlan 校验应用规格并渲染安装计划（模板 → 变量 → compose）。
// 按部署类型分派：binary 走 buildBinaryInstallPlan（compose / 数据库 / 挂载
// 链路不参与）；此前未分派、二进制应用误入 docker 路径，空编排注入网络
// 声明会触发 nil map panic 拖垮面板进程（见 store_network_inject.go）。
func (s *StoreService) taskStepPlan(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		spec, err := ParseStoreApp([]byte(tc.app.Spec))
		if err != nil {
			return err
		}
		// 二进制类型：buildBinaryInstallPlan 内含架构 / 渠道 / 必填项 / 自定义
		// 变量门禁，与 docker 路径同口径
		if strings.EqualFold(tc.req.Type, StoreTypeBinary) {
			plan, err := s.buildBinaryInstallPlan(tc.app, spec, tc.req)
			if err != nil {
				return err
			}
			tc.spec, tc.plan = spec, plan
			r.Logf(`二进制应用安装计划渲染完成：下载 %s，可执行文件 %s，unit %s`,
				plan.Binary.URL, plan.Binary.BinaryPath, plan.Binary.UnitFile)
			return nil
		}
		if strings.EqualFold(tc.req.Type, StoreTypePackage) {
			plan, err := s.buildPackageInstallPlan(tc.app, spec, tc.req)
			if err != nil {
				return err
			}
			tc.spec, tc.plan = spec, plan
			r.Logf(`原生包应用安装计划渲染完成：格式 %s，下载 %s，服务 %s`,
				plan.Package.Format, plan.Package.URL, plan.Package.Service)
			return nil
		}
		if err := CheckStoreArch(spec); err != nil {
			return err
		}
		if err := CheckStoreChannel(spec, tc.req.Channel); err != nil {
			return err
		}
		if err := CheckStoreRequired(spec, tc.req.Values, storeCustomSet(tc.req.CustomOptions)); err != nil {
			return err
		}
		// 一键更新不重复创建数据库关联：关联记录与账密在安装时已确定，
		// 重新解析只会生成新密码并把运行中的应用连接串改坏，因此整段跳过
		// （required 组也不会因缺表单而拦截更新）。
		var dbRes []*storeDatabaseResolve
		if !tc.req.Upgrade {
			dbRes, err = s.resolveStoreDatabases(spec, tc.req.Databases)
			if err != nil {
				return err
			}
		}
		tc.spec, tc.dbRes = spec, dbRes
		plan, err := s.buildInstallPlan(tc.app, spec, tc.req, dbRes)
		if err != nil {
			return err
		}
		tc.plan = plan
		r.Logf(`安装计划渲染完成：%d 个变量，编排文件 %d 字节`, len(plan.Vars), len(plan.Compose))
		for _, res := range dbRes {
			if strings.Compare(res.link.Name, ``) != 0 {
				r.Logf(`将关联数据库：实例 %s / 库 %s`, res.link.InstanceName, res.link.Name)
			} else {
				r.Logf(`将关联数据库：实例 %s（%s:%d）`, res.link.InstanceName, res.link.Host, res.link.Port)
			}
		}
		return nil
	}
}

// taskStepPortCheck 安装前检查宿主机端口占用：有冲突时中止安装，
// 避免落盘 / 拉取镜像后才发现端口不可用；本应用自身容器占用的端口（重装 /
// 修复场景）已在计划阶段排除，不会误判。
func (s *StoreService) taskStepPortCheck(tc *storeTaskContext) tasksvc.StepFunc {
	return func(_ context.Context, r *tasksvc.Runner) error {
		if len(tc.plan.PortConflicts) == 0 {
			r.Logf(`应用声明的宿主机端口均可用`)
			return nil
		}
		for _, conflict := range tc.plan.PortConflicts {
			r.Logf(`✖ %s`, conflict)
		}
		return fmt.Errorf(`端口占用冲突：%s；请返回安装向导修改宿主机端口，或先停止占用该端口的服务`,
			strings.Join(tc.plan.PortConflicts, `；`))
	}
}

// taskStepWriteFiles 写 compose.yaml 与 .env（幂等，重复安装覆盖）
func (s *StoreService) taskStepWriteFiles(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		return s.writePlanFiles(tc.plan, workDirOfPlan(tc.plan))
	}
}

// taskStepMounts 按声明准备挂载目录属主
func (s *StoreService) taskStepMounts(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		logs, warnings := prepareStoreMountDirs(tc.plan.Mounts)
		tc.mountLogs = formatStoreMountLogs(logs, warnings)
		for _, line := range splitStoreLogLines(tc.mountLogs) {
			r.Logf(`%s`, line)
		}
		return nil
	}
}

// taskStepFirewall 按用户勾选放行系统防火墙端口（与同步路径同口径：
// 失败仅记日志不阻塞安装；未勾选任何端口时输出跳过说明便于排查）。
func (s *StoreService) taskStepFirewall(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		ports := resolveStoreFirewallPorts(tc.req.Ports, tc.plan.Vars)
		if len(ports) == 0 {
			r.Logf(`未勾选需要放行的防火墙端口，跳过`)
			return nil
		}
		r.Logf(`将放行防火墙端口：%s`, storeFirewallPortsText(ports))
		logs := s.openStorePortsFirewall(ports)
		for _, line := range splitStoreLogLines(logs) {
			r.Logf(`%s`, line)
		}
		return nil
	}
}

// taskStepDatabase 创建关联的数据库与账号（失败时不启动容器）。
// 与同步路径共用 applyStoreDatabases：按组与实例类型分发
// （MySQL/MariaDB/PostgreSQL 建库建账号，Redis/valkey 仅确认连通）。
func (s *StoreService) taskStepDatabase(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if len(tc.dbRes) == 0 {
			r.Logf(`该应用未声明数据库关联，跳过`)
			return nil
		}
		links, logs, err := s.applyStoreDatabases(tc.dbRes)
		for _, line := range splitStoreLogLines(logs) {
			r.Logf(`%s`, line)
		}
		tc.dbLinks = links
		return err
	}
}

// taskStepInitFiles 配置初始化：按 [volumes.sync] 声明先创建容器（不启动），
// 再用 docker compose cp 把容器内的默认配置复制到宿主机缺失的路径。
// 用户已有的文件不动；失败按声明的 require 决定中断或仅告警。
func (s *StoreService) taskStepInitFiles(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		ops := tc.plan.Syncs
		if len(ops) == 0 || strings.Compare(tc.plan.Compose, ``) == 0 {
			r.Logf(`无需初始化配置文件（未声明同步或宿主机已有配置），跳过`)
			return nil
		}
		created, err := s.ensureStoreContainerCreated(ctx, r, tc.plan)
		if err != nil {
			return err
		}
		if created {
			r.Logf(`容器已创建但未启动（配置初始化需要容器存在），同步后由启动步骤拉起`)
		} else {
			r.Logf(`容器已存在，跳过创建`)
		}
		logs, warnings, err := applyStoreSyncs(workDirOfPlan(tc.plan), ops)
		tc.syncLogs = formatStoreSyncLogs(splitStoreLogLines(logs), warnings)
		for _, line := range splitStoreLogLines(tc.syncLogs) {
			r.Logf(`%s`, line)
		}
		return err
	}
}

// ensureStoreContainerCreated 确保容器已创建但未启动（docker compose create）。
// 已有容器（重装 / 升级）时不再 create：配置初始化是「补缺失」，重建容器徒增
// 启动与镜像等待时间，且 cp 对已存在的容器同样可用。
// 返回本次是否真的执行了创建。
func (s *StoreService) ensureStoreContainerCreated(ctx context.Context, r *tasksvc.Runner, plan *StoreInstallPlan) (bool, error) {
	workDir := workDirOfPlan(plan)
	if storeComposeServiceRunning(workDir) {
		return false, nil
	}
	out, err := runStoreComposeInTask(ctx, r, workDir, `create`)
	if err != nil {
		return false, composeErrWithOutput(fmt.Errorf(`创建容器失败（配置初始化需要容器存在）: %w`, err), out)
	}
	return true, nil
}

// storeComposeServiceRunning 应用是否已有容器存在（运行中或已停止）。
// 查询失败按「存在」处理：宁可跳过 create（cp 仍会执行）也不要重复创建容器。
func storeComposeServiceRunning(workDir string) bool {
	out, err := runStoreCompose(storeComposeTimeout, workDir, `ps`, `-a`, `-q`)
	if err != nil {
		return true
	}
	return strings.Compare(strings.TrimSpace(out), ``) != 0
}

// taskStepStart docker compose up -d 启动容器（未勾选自动启动或无编排时跳过）
func (s *StoreService) taskStepStart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if !tc.req.AutoStart || strings.Compare(tc.plan.Compose, ``) == 0 {
			r.Logf(`跳过容器启动（自动启动=%v，编排文件=%v）`, tc.req.AutoStart, strings.Compare(tc.plan.Compose, ``) != 0)
			return nil
		}
		out, err := s.startStoreCompose(ctx, r, tc.plan, tc.req.AutoStart)
		if strings.Compare(out, ``) != 0 {
			for _, line := range splitStoreLogLines(out) {
				r.Logf(`%s`, line)
			}
		}
		return err
	}
}

// taskStepUpstream 为勾选「创建节点与上游」的端口创建后端节点资源与上游
// 资产（幂等，失败仅记日志不影响安装结果）；逐端口结果写入任务日志。
func (s *StoreService) taskStepUpstream(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		logs := s.ensureAppUpstreams(tc.app.Ident, tc.req.Ports, tc.plan.Vars)
		if len(logs) == 0 {
			r.Logf(`未勾选「创建节点与上游」的端口，跳过`)
			return nil
		}
		for _, line := range logs {
			r.Logf(`%s`, line)
		}
		return nil
	}
}

// taskStepRegister 写安装记录并按需自动注册数据库实例
func (s *StoreService) taskStepRegister(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		executed := tc.req.AutoStart && (strings.Compare(tc.plan.Compose, ``) != 0 || tc.plan.Binary != nil || tc.plan.Package != nil)
		// 安装版本：计划构建时已按选定 tag 覆盖（无 tag 时为商店描述版本）
		version := tc.plan.Version
		aiUuid, aiModel := aiBindingOf(tc.plan.AI)
		// 一键更新沿用原记录的安装时间与 AI 绑定（计划里解析不出账户时保留旧值）
		installedAt, aiUuid, aiModel := storeUpgradePreserved(tc, aiUuid, aiModel)
		result := &StoreInstallResult{
			AIAccountUuid: aiUuid,
			AIModel:       aiModel,
			Ident:         tc.app.Ident,
			Type:          tc.req.Type,
			Version:       version,
			Compose:       tc.plan.Compose,
			Edited:        strings.Compare(tc.req.ComposeOverride, ``) != 0 && !tc.req.Upgrade,
			WorkDir:       workDirOfPlan(tc.plan),
			EnvFile:       tc.plan.EnvFile,
			Example:       tc.plan.ExampleFile,
			Vars:          formatStoreVars(storeVariablesOf(tc.plan.Vars)),
			Executed:      executed,
			Logs:          joinStoreLogs(tc.mountLogs, tc.syncLogs),
			AppliedAt:     util.ToUint(time.Now().Unix()),
			InstalledAt:   installedAt,
			DBLinks:       tc.dbLinks,
		}
		if err := repositorySetStoreInstalled(tc.app.Id, result, tc.req.InstalledBy); err != nil {
			return err
		}
		// 更新成功后失效版本检测缓存，列表不再沿用更新前的实际版本 / 可升级结果
		if tc.req.Upgrade {
			clearStoreDockerUpdateCache(tc.app.Ident)
			clearStoreAppTagCache(tc.app, tc.req.Type)
			if tc.plan.Binary != nil {
				clearStoreBinaryVersionCache(workDirOfPlan(tc.plan), tc.plan.Binary.BinaryPath)
			}
		}
		maybeRegisterStoreDBInstance(tc.app.Ident, version, tc.plan.Vars)
		// 成功摘要随任务终态推送通知与进度页展示（比统一文案更有信息量）
		r.SetResult(`%s %s 安装成功`, tc.app.Ident, version)
		logger.Info(`商店应用安装完成（任务中心）`,
			zap.String(`ident`, tc.app.Ident), zap.String(`version`, version))
		return nil
	}
}
