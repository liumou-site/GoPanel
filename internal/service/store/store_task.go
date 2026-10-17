// store_task.go 商店应用安装的后台任务化。
//
// execute=true 的安装改为创建任务中心任务并立即返回任务 ID：渲染计划、
// 落盘、预拉取镜像、关联数据库、启动容器、登记记录各步骤由后台 goroutine
// 顺序执行，前端只是弹出后台的实时进度（轮询任务详情），HTTP 请求不再
// 阻塞等待安装，也就没有「镜像太大导致前端超时」这一说。
//
// 任务开放强制终止（ForceStop=true）：安装类属于无害任务，中途终止只会
// 留下可重装的半成品（镜像已拉到本地，重装反而更快），用户不必干等。
// execute=false（仅生成计划）保持同步路径不变。
package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/task"

	tasksvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/task"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// storeTaskContext 单次安装任务的步骤间共享数据（闭包持有，串行执行无竞态）
type storeTaskContext struct {
	app   *storedata.App
	req   *StoreApplyRequest
	spec  *StoreAppSpec
	plan  *StoreInstallPlan
	dbRes []*storeDatabaseResolve
	// mountLogs 挂载目录准备阶段的输出
	mountLogs string
	// syncLogs 配置初始化阶段的输出
	syncLogs string
}

// ApplyStoreTask 创建安装任务并立即返回任务 ID（后台 goroutine 执行安装）。
// 同一应用存在运行中的安装任务时返回 ErrTaskRunning（防重入）。
// 步骤列表按应用类型组装：docker 走 compose 链路（镜像预拉取 / 挂载 / 数据库 /
// 容器启动），binary 走下载解压 + systemd 链路（见 store_binary_task.go）。
func (s *StoreService) ApplyStoreTask(app *storedata.App, req *StoreApplyRequest) (string, error) {
	// 步骤间共享数据由闭包持有，任务内串行执行无竞态
	tc := &storeTaskContext{app: app, req: req}
	var steps []tasksvc.Step
	spec, perr := ParseStoreApp([]byte(app.Spec))
	if perr != nil {
		return ``, fmt.Errorf(`解析应用描述失败: %w`, perr)
	}
	// 部署类型：多类型应用由请求指定（Type 为空取主类型），归一化后写入请求
	typ, terr := resolveStoreInstallType(spec, req.Type)
	if terr != nil {
		return ``, terr
	}
	tc.req.Type = typ
	if typ == StoreTypeBinary {
		steps = s.binaryTaskSteps(tc)
	} else {
		steps = s.dockerTaskSteps(tc)
	}
	// 安装记录先落「安装中」：应用列表在安装期间就能看到这条记录。
	// 放在创建任务之前，是为了避免「任务跑完才写 installing」把终态又冲掉；
	// 任务创建失败（同应用已有运行中任务）时把这条占位记录修正掉。
	s.markInstallPending(app, req)
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateInstall,
		Name:         fmt.Sprintf(`安装 [%s]`, app.Ident),
		ResourceUuid: app.Ident,
		ForceStop:    true, // 安装属无害任务：允许在任务中心强制终止
		// 任务失败 / 被终止时修正安装记录状态（成功由登记步骤覆盖）
		OnFinish: s.markInstallInterruptedByTask,
	}, steps...)
	if err != nil {
		s.markInstallInterrupted(app.Ident)
		return ``, err
	}
	return id, nil
}

// dockerTaskSteps docker 类型应用的安装步骤（compose 链路）
func (s *StoreService) dockerTaskSteps(tc *storeTaskContext) []tasksvc.Step {
	return []tasksvc.Step{
		{Name: `校验并渲染安装计划`, Fn: s.taskStepPlan(tc)},
		{Name: `落盘编排与环境变量文件`, Fn: s.taskStepWriteFiles(tc)},
		// 镜像预拉取：把大镜像的下载时间放在「启动容器」之前单独成步，
		// 既让进度条与逐层日志如实反映最耗时的阶段，也让强制终止能就地
		// 打断拉取（不再等 docker compose up 自己撞超时）
		{Name: `预拉取镜像`, Fn: s.taskStepPullImages(tc)},
		{Name: `准备挂载目录`, Fn: s.taskStepMounts(tc)},
		{Name: `开放防火墙端口`, Fn: s.taskStepFirewall(tc)},
		{Name: `关联数据库`, Fn: s.taskStepDatabase(tc)},
		{Name: `初始化配置文件`, Fn: s.taskStepInitFiles(tc)},
		{Name: `启动容器`, Fn: s.taskStepStart(tc)},
		{Name: `创建后端节点与上游`, Fn: s.taskStepUpstream(tc)},
		{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
	}
}

// taskStepPlan 校验应用规格并渲染安装计划（模板 → 变量 → compose）
func (s *StoreService) taskStepPlan(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		spec, err := ParseStoreApp([]byte(tc.app.Spec))
		if err != nil {
			return err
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
		dbRes, err := s.resolveStoreDatabases(spec, tc.req.Databases)
		if err != nil {
			return err
		}
		tc.spec, tc.dbRes = spec, dbRes
		plan, err := s.buildInstallPlan(tc.app, spec, tc.req, dbRes)
		if err != nil {
			return err
		}
		tc.plan = plan
		if tc.req.Type == StoreTypeBinary && plan.Binary != nil {
			r.Logf(`二进制应用安装计划渲染完成：下载 %s，可执行文件 %s，unit %s`,
				plan.Binary.URL, plan.Binary.BinaryPath, plan.Binary.UnitFile)
			return nil
		}
		r.Logf(`安装计划渲染完成：%d 个变量，编排文件 %d 字节`, len(plan.Vars), len(plan.Compose))
		for _, res := range dbRes {
			if res.link.Name != `` {
				r.Logf(`将关联数据库：实例 %s / 库 %s`, res.link.InstanceName, res.link.Name)
			} else {
				r.Logf(`将关联数据库：实例 %s（%s:%d）`, res.link.InstanceName, res.link.Host, res.link.Port)
			}
		}
		return nil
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
		logs, _ := s.openStorePortsFirewall(ports)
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
		logs, err := s.applyStoreDatabases(tc.dbRes)
		for _, line := range splitStoreLogLines(logs) {
			r.Logf(`%s`, line)
		}
		return err
	}
}

// taskStepInitFiles 配置初始化：按 [volumes.sync] 声明先创建容器（不启动），
// 再用 docker compose cp 把容器内的默认配置复制到宿主机缺失的路径。
// 用户已有的文件不动；失败按声明的 require 决定中断或仅告警。
func (s *StoreService) taskStepInitFiles(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		ops := tc.plan.Syncs
		if len(ops) == 0 || tc.plan.Compose == `` {
			r.Logf(`无需初始化配置文件（未声明同步或宿主机已有配置），跳过`)
			return nil
		}
		created, err := s.ensureStoreContainerCreated(tc.plan)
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
func (s *StoreService) ensureStoreContainerCreated(plan *StoreInstallPlan) (bool, error) {
	workDir := workDirOfPlan(plan)
	running := storeComposeServiceRunning(workDir)
	if running {
		return false, nil
	}
	out, err := runStoreCompose(storeComposeTimeout, workDir, `create`)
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
	return strings.TrimSpace(out) != ``
}

// taskStepStart docker compose up -d 启动容器（未勾选自动启动或无编排时跳过）
func (s *StoreService) taskStepStart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if !tc.req.AutoStart || tc.plan.Compose == `` {
			r.Logf(`跳过容器启动（自动启动=%v，编排文件=%v）`, tc.req.AutoStart, tc.plan.Compose != ``)
			return nil
		}
		out, err := s.startStoreCompose(tc.plan, tc.req.AutoStart)
		if out != `` {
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
		executed := tc.req.AutoStart && (tc.plan.Compose != `` || tc.plan.Binary != nil)
		result := &StoreInstallResult{
			Ident:     tc.app.Ident,
			Type:      tc.req.Type,
			Version:   tc.app.Version,
			Compose:   tc.plan.Compose,
			Edited:    tc.req.ComposeOverride != ``,
			WorkDir:   workDirOfPlan(tc.plan),
			EnvFile:   tc.plan.EnvFile,
			Example:   tc.plan.ExampleFile,
			Vars:      formatStoreVars(storeVariablesOf(tc.plan.Vars)),
			Executed:  executed,
			Logs:      joinStoreLogs(tc.mountLogs, tc.syncLogs),
			AppliedAt: util.ToUint(time.Now().Unix()),
		}
		if err := repositorySetStoreInstalled(tc.app.Id, result, tc.req.InstalledBy); err != nil {
			return err
		}
		maybeRegisterStoreDBInstance(tc.app.Ident, tc.app.Version, tc.plan.Vars)
		// 成功摘要随任务终态推送通知与进度页展示（比统一文案更有信息量）
		r.SetResult(`%s %s 安装成功`, tc.app.Ident, tc.app.Version)
		logger.Info(`商店应用安装完成（任务中心）`,
			zap.String(`ident`, tc.app.Ident), zap.String(`version`, tc.app.Version))
		return nil
	}
}
