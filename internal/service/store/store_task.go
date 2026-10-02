// store_task.go 商店应用安装的后台任务化。
//
// execute=true 的安装改为创建任务中心任务并立即返回任务 ID：渲染计划、
// 落盘、关联数据库、启动容器、登记记录各步骤由后台 goroutine 顺序执行，
// 前端轮询任务详情获取进度与 compose 输出（HTTP 请求不再阻塞等待安装）。
// execute=false（仅生成计划）保持同步路径不变。
package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou.site/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou.site/GoPanel/internal/model/task"

	dbservice "cnb.cool/liumou.site/GoPanel/internal/service/database"
	tasksvc "cnb.cool/liumou.site/GoPanel/internal/service/task"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// storeTaskContext 单次安装任务的步骤间共享数据（闭包持有，串行执行无竞态）
type storeTaskContext struct {
	app   *storedata.App
	req   *StoreApplyRequest
	spec  *StoreAppSpec
	plan  *StoreInstallPlan
	dbRes *storeDatabaseResolve
	// mountLogs 挂载目录准备阶段的输出
	mountLogs string
}

// ApplyStoreTask 创建安装任务并立即返回任务 ID（后台 goroutine 执行安装）。
// 同一应用存在运行中的安装任务时返回 ErrTaskRunning（防重入）。
func (s *StoreService) ApplyStoreTask(app *storedata.App, req *StoreApplyRequest) (string, error) {
	// 步骤间共享数据由闭包持有，任务内串行执行无竞态
	tc := &storeTaskContext{app: app, req: req}
	steps := []tasksvc.Step{
		{Name: `校验并渲染安装计划`, Fn: s.taskStepPlan(tc)},
		{Name: `落盘编排与环境变量文件`, Fn: s.taskStepWriteFiles(tc)},
		{Name: `准备挂载目录`, Fn: s.taskStepMounts(tc)},
		{Name: `关联数据库`, Fn: s.taskStepDatabase(tc)},
		{Name: `启动容器`, Fn: s.taskStepStart(tc)},
		{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
	}
	id, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:       taskdata.TypeApp,
		Operate:    taskdata.OperateInstall,
		Name:       fmt.Sprintf(`安装 [%s]`, app.Ident),
		ResourceId: app.Id,
	}, steps...)
	if err != nil {
		return ``, err
	}
	return id, nil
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
		dbRes, err := s.resolveStoreDatabase(spec, tc.req.Database)
		if err != nil {
			return err
		}
		tc.spec, tc.dbRes = spec, dbRes
		plan, err := s.buildInstallPlan(tc.app, spec, tc.req, dbRes)
		if err != nil {
			return err
		}
		tc.plan = plan
		r.Logf(`安装计划渲染完成：%d 个变量，编排文件 %d 字节`, len(plan.Vars), len(plan.Compose))
		if dbRes != nil {
			r.Logf(`将关联数据库：实例 %s / 库 %s`, dbRes.link.InstanceName, dbRes.link.Name)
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

// taskStepDatabase 创建关联的数据库与账号（失败时不启动容器）
func (s *StoreService) taskStepDatabase(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if tc.dbRes == nil {
			r.Logf(`该应用未声明数据库关联，跳过`)
			return nil
		}
		if err := dbservice.Svc.StoreMySQLEnsure(tc.dbRes.instance, tc.dbRes.link.Name,
			tc.dbRes.link.Username, tc.dbRes.password); err != nil {
			return fmt.Errorf(`数据库关联失败（实例 %s / 库 %s）: %w`,
				tc.dbRes.link.InstanceName, tc.dbRes.link.Name, err)
		}
		r.Logf(`数据库关联成功：实例 %s 创建库 %s，账号 %s@%%`,
			tc.dbRes.link.InstanceName, tc.dbRes.link.Name, tc.dbRes.link.Username)
		return nil
	}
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

// taskStepRegister 写安装记录并按需自动注册数据库实例
func (s *StoreService) taskStepRegister(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		result := &StoreInstallResult{
			Ident:     tc.app.Ident,
			Version:   tc.app.Version,
			Compose:   tc.plan.Compose,
			Edited:    tc.req.ComposeOverride != ``,
			WorkDir:   workDirOfPlan(tc.plan),
			EnvFile:   tc.plan.EnvFile,
			Example:   tc.plan.ExampleFile,
			Vars:      formatStoreVars(storeVariablesOf(tc.plan.Vars)),
			Executed:  tc.req.AutoStart && tc.plan.Compose != ``,
			Logs:      tc.mountLogs,
			AppliedAt: uint(time.Now().Unix()),
		}
		if err := repositorySetStoreInstalled(tc.app.Id, result, tc.req.InstalledBy); err != nil {
			return err
		}
		maybeRegisterStoreDBInstance(tc.app.Ident, tc.app.Version, tc.plan.Vars)
		logger.Info(`商店应用安装完成（任务中心）`,
			zap.String(`ident`, tc.app.Ident), zap.String(`version`, tc.app.Version))
		return nil
	}
}

// workDirOfPlan 应用工作目录（.env 所在目录）
func workDirOfPlan(plan *StoreInstallPlan) string {
	return filepath.Dir(plan.EnvFile)
}

// splitStoreLogLines 把命令输出按行拆开（去空行，最多保留 40 行防刷屏）
func splitStoreLogLines(out string) []string {
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if line = strings.TrimRight(line, " \t"); line != `` {
			lines = append(lines, line)
		}
	}
	if len(lines) > 40 {
		lines = append([]string{fmt.Sprintf(`（前 %d 行已省略）`, len(lines)-40)}, lines[len(lines)-40:]...)
	}
	return lines
}
