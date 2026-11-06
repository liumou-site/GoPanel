// setup_task.go 一键配置后台任务：步骤编排与 guacd 版本兜底。
//
// 任务由 internal/service/task 承载（日志落文件、前端轮询），本文件只负责
// 把命令序列编排成步骤：发行版校验已在 plan 阶段完成，这里直接推进安装、
// 处理 guacd 低版本、启用系统服务、写入配置并热应用。
package desktop

import (
	"context"
	"fmt"
	"time"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// CreateSetupTask 创建一键配置后台任务，返回任务 ID（供前端 TaskProgress 轮询）。
func CreateSetupTask(req desktopdata.SetupRequest) (string, error) {
	plan := SetupPlanNow(req)
	if !plan.Supported {
		return ``, fmt.Errorf(`当前环境不支持快捷配置：%s`, plan.Reason)
	}
	return tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeDesktop,
		Operate:      taskdata.OperateDesktopSetup,
		Name:         `远程桌面一键配置`,
		ResourceUuid: `desktop`, // 同一时间只允许一个配置任务
		ForceStop:    true,      // 安装类任务中途终止只留下可重装的半成品
	}, setupSteps(req, plan)...)
}

// setupSteps 把命令清单编排为任务步骤（与 plan 共用 desktopSetupCmds）。
func setupSteps(req desktopdata.SetupRequest, plan *desktopdata.SetupPlan) []tasksvc.Step {
	cmds := desktopSetupCmds()
	steps := make([]tasksvc.Step, 0, len(cmds)+3)
	for _, cmd := range cmds {
		cmd := cmd
		steps = append(steps, tasksvc.Step{
			Name: cmd.Title,
			Fn: func(ctx context.Context, r *tasksvc.Runner) error {
				// 已满足且非强制：跳过安装（apt update 无条件执行）
				if cmd.Key != `` && !req.Force && componentInstalled(plan, cmd.Key) {
					r.Logf(`✓ %s 已满足，跳过安装`, cmd.Title)
					return nil
				}
				r.Logf(`$ %s`, cmd.Display)
				return r.RunStreamed(ctx, cmd.Argv, setupEnv)
			},
		})
	}
	steps = append(steps,
		tasksvc.Step{Name: `校验 guacd 版本并兜底`, Fn: stepEnsureGuacd},
		tasksvc.Step{Name: `启用系统服务并等待就绪`, Fn: stepEnableServices},
		tasksvc.Step{Name: `写入面板配置 [desktop]`, Fn: stepWriteConfig},
	)
	return steps
}

// componentInstalled 从预检计划里取某组件已装状态。
func componentInstalled(plan *desktopdata.SetupPlan, key string) bool {
	for _, c := range plan.Components {
		if c.Key == key {
			return c.Installed
		}
	}
	return false
}

// stepEnsureGuacd 版本判定与兜底：≥1.5.0 用 systemd；否则 Docker 兜底。
func stepEnsureGuacd(ctx context.Context, r *tasksvc.Runner) error {
	if !guacdInstalled() {
		return fmt.Errorf(`未找到 guacd，请检查安装步骤日志`)
	}
	version, known := guacdVersion()
	if known && guacdVersionSupported(version) {
		r.Logf(`✓ guacd %s 满足要求（≥ 1.5.0），启用 systemd 服务`, version)
		if err := runSystemctl(ctx, r, `enable`, `--now`, `guacd`); err != nil {
			return fmt.Errorf(`启用 guacd 服务失败：%w`, err)
		}
		return nil
	}
	r.Logf(`⚠ 检测到 guacd %s，低于要求的 1.5.0，尝试 Docker 兜底`, version)
	if !lookPathOK(`docker`) {
		return fmt.Errorf(`guacd 版本过低且未检测到 docker，无法兜底；请参考官方文档手动升级：https://docs.gopanel.liumou.site/guide/desktop`)
	}
	r.Logf(`改用 Docker 运行 %s 作为 guacd 网关（host 网络，127.0.0.1:4822）`, dockerGuacdImage)
	// 同名旧容器先移除（忽略不存在的错误）
	_ = runDocker(ctx, r, `rm`, `-f`, dockerGuacdContainer)
	if err := runDocker(ctx, r, `run`, `-d`,
		`--name`, dockerGuacdContainer,
		`--network`, `host`,
		`--restart`, `unless-stopped`,
		dockerGuacdImage,
	); err != nil {
		return err
	}
	r.Logf(`✓ Docker guacd 已启动`)
	return nil
}

// stepEnableServices 启用显示管理器并等待显示 / 网关就绪。
func stepEnableServices(ctx context.Context, r *tasksvc.Runner) error {
	if !x11DesktopInstalled() {
		r.Logf(`未检测到 X11 桌面，跳过显示管理器启用`)
	} else {
		if err := runSystemctl(ctx, r, `set-default`, `graphical.target`); err != nil {
			r.Logf(`⚠ 设置图形启动目标失败（可忽略）：%v`, err)
		}
		if err := runSystemctl(ctx, r, `enable`, `--now`, `lightdm`); err != nil {
			return fmt.Errorf(`启用 lightdm 失败：%w`, err)
		}
		r.Logf(`✓ lightdm 已启用并启动，等待显示 :0 就绪`)
		if err := waitDisplay(ctx, `:0`, 90*time.Second); err != nil {
			r.Logf(`⚠ 等待显示 :0 超时：%v（可登录后重新自检）`, err)
		} else {
			r.Logf(`✓ 显示 :0 已就绪`)
		}
	}
	// guacd 端口就绪（systemd 或 docker 路径都监听 127.0.0.1:4822）
	if err := waitPort(ctx, `127.0.0.1:4822`, 30*time.Second); err != nil {
		return fmt.Errorf(`等待 guacd 端口 4822 就绪超时：%w`, err)
	}
	r.Logf(`✓ guacd 端口就绪`)
	return nil
}

// stepWriteConfig 合并写入 [desktop] 并热应用。
func stepWriteConfig(_ context.Context, r *tasksvc.Runner) error {
	path := currentConfigFile()
	if path == `` {
		r.Logf(`⚠ 未检测到面板配置文件（容器 / 环境变量形态），跳过写配置`)
		r.Logf(`请改用 GOPANEL_DESKTOP_* 环境变量或手动编辑配置后重启面板`)
		return nil
	}
	r.Logf(`备份并写入配置：%s`, path)
	if err := mergeDesktopConfig(path); err != nil {
		return fmt.Errorf(`写入 [desktop] 配置失败：%w`, err)
	}
	r.Logf(`✓ 配置已写入，热加载运行参数`)
	applyDesktopConfig()
	return nil
}
