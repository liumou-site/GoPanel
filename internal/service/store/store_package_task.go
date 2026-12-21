// store_package_task.go 原生包应用的后台安装步骤。
// 下载包 → 系统包管理器本地安装（不解析依赖）→ 由包自带 systemd 单元拉起服务 →
// 防火墙 / 登记。服务单元来自安装包，面板不写 unit、不注入 .env。
package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// packageTaskSteps 原生包应用的安装 / 更新步骤列表。
func (s *StoreService) packageTaskSteps(tc *storeTaskContext) []tasksvc.Step {
	if tc.req.Upgrade {
		return []tasksvc.Step{
			{Name: `校验并渲染更新计划`, Fn: s.taskStepPlan(tc)},
			{Name: `下载新版安装包`, Fn: s.taskStepPackageDownload(tc)},
			{Name: `安装新版包`, Fn: s.taskStepPackageInstall(tc)},
			{Name: `按原状态恢复服务`, Fn: s.taskStepPackageRestart(tc)},
			{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
		}
	}
	steps := []tasksvc.Step{
		{Name: `校验并渲染安装计划`, Fn: s.taskStepPlan(tc)},
		{Name: `检查端口占用`, Fn: s.taskStepPortCheck(tc)},
		{Name: `落盘环境变量文件`, Fn: s.taskStepBinaryEnv(tc)},
		{Name: `下载安装包`, Fn: s.taskStepPackageDownload(tc)},
		{Name: `安装原生包`, Fn: s.taskStepPackageInstall(tc)},
	}
	if tc.spec != nil && strings.Compare(tc.spec.EngineMirror, ``) != 0 {
		steps = append(steps, tasksvc.Step{Name: `初始化镜像加速`, Fn: s.taskStepEngineMirror(tc)})
	}
	return append(steps,
		tasksvc.Step{Name: `启动服务`, Fn: s.taskStepPackageStart(tc)},
		tasksvc.Step{Name: `开放防火墙端口`, Fn: s.taskStepFirewall(tc)},
		tasksvc.Step{Name: `登记安装记录`, Fn: s.taskStepRegister(tc)},
	)
}

// storePackageUnit 包自带 systemd 单元名（不含后缀时补 .service）。
func storePackageUnit(name string) string {
	if strings.HasSuffix(name, `.service`) {
		return name
	}
	return name + `.service`
}

// taskStepPackageDownload 下载 deb / rpm 到工作目录；离线安装直接取上传的安装包。
func (s *StoreService) taskStepPackageDownload(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		pkg := tc.plan.Package
		if pkg == nil {
			return fmt.Errorf(`缺少原生包安装计划（[package] 描述段）`)
		}
		if tc.req.Offline {
			local, err := s.storeOfflinePackageArchive(tc.app.Ident, pkg.Format)
			if err != nil {
				if tc.req.Upgrade {
					return fmt.Errorf(`获取离线安装包失败（现有应用未做任何改动）: %w`, err)
				}
				return err
			}
			r.Logf(`离线安装：直接使用上传的安装包 %s`, local)
			tc.plan.Package.URL = local
			return nil
		}
		r.Logf(`下载安装包：%s（格式 %s）`, pkg.URL, pkg.Format)
		target, err := storeDownloadTo(storeDownloadParams{
			Ctx: ctx, Runner: r, WorkDir: pkg.WorkDir, URL: pkg.URL, FileName: pkg.PackageFile,
		})
		if err != nil {
			if tc.req.Upgrade {
				return fmt.Errorf(`下载新版安装包失败（现有应用未做任何改动）: %w`, err)
			}
			return err
		}
		r.Logf(`安装包已下载：%s`, target)
		return nil
	}
}

// taskStepPackageInstall 调用本地包管理器安装（失败时输出含依赖缺失诊断）。
func (s *StoreService) taskStepPackageInstall(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		pkg := tc.plan.Package
		if err := storePackageRequireRoot(); err != nil {
			return err
		}
		file := pkg.URL
		if !tc.req.Offline {
			file = filepath.Join(pkg.WorkDir, pkg.PackageFile)
		}
		argv := storePackageInstallArgs(pkg.Format, file)
		r.Logf(`安装原生包：%s`, strings.Join(argv, ` `))
		if err := storePackageRun(ctx, r, argv); err != nil {
			return err
		}
		return storePackageWriteMeta(pkg.WorkDir, pkg)
	}
}

// taskStepPackageStart 勾选自动启动时 enable + start 包自带单元。
func (s *StoreService) taskStepPackageStart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		unit := storePackageUnit(tc.plan.Package.Service)
		if !tc.req.AutoStart {
			r.Logf(`未勾选自动启动，服务 %s 未启动（systemctl start %s 可手动启动）`, unit, unit)
			return nil
		}
		if out, err := storeSystemctlInTask(ctx, r, `enable`, unit); err != nil {
			r.Logf(`enable 失败（%v），仅执行 start`, err)
		} else if out = strings.TrimSpace(out); strings.Compare(out, ``) != 0 {
			r.Logf(`%s`, out)
		}
		out, err := storeSystemctlInTask(ctx, r, `start`, unit)
		for _, line := range splitStoreLogLines(out) {
			r.Logf(`%s`, line)
		}
		return err
	}
}

// taskStepPackageRestart 更新后按原运行状态恢复服务（原来没跑就不拉起）。
func (s *StoreService) taskStepPackageRestart(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		unit := storePackageUnit(tc.plan.Package.Service)
		wasRunning := strings.Compare(storeSystemdActive(unit), `running`) == 0
		out, err := storeSystemctlInTask(ctx, r, `restart`, unit)
		for _, line := range splitStoreLogLines(out) {
			r.Logf(`%s`, line)
		}
		if err != nil {
			return err
		}
		if !wasRunning {
			_, err = storeSystemctlInTask(ctx, r, `stop`, unit)
		}
		return err
	}
}
