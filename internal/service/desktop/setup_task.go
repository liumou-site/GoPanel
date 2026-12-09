// setup_task.go 一键配置后台任务：步骤编排与 guacd 就绪校验。
//
// 任务由 internal/service/task 承载（日志落文件、前端轮询），本文件只负责
// 把安装编排成步骤：发行版 / 包管理器校验已在 plan 阶段完成，这里落盘执行
// 内嵌适配脚本（多发行版装包）、校验 guacd、启用系统服务、写入配置并热应用。
// guacd 本体由「应用商店」的 guacd 应用提供（容器化部署），这里只校验连通性
// 与版本，不负责安装。
package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// 显示就绪等待的口径（见 stepEnableServices；显示号用 desktop.go 的
// defaultDisplay）：
//   - 首次等待 30s：有显示设备的机器 Xorg 数秒内就绪，超时即按无头补救；
//   - 补救后二次等待 25s：Xorg 加载 dummy 配置 + lightdm 拉起 greeter 的余量。
const (
	displayWaitInitial = 30 * time.Second
	displayWaitRetry   = 25 * time.Second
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

// setupSteps 把安装编排为任务步骤：执行适配脚本（装包）→ 校验 guacd →
// 启用系统服务 → 写入配置。与 plan 共用同一份脚本调用口径（setup_cmd.go）。
func setupSteps(req desktopdata.SetupRequest, plan *desktopdata.SetupPlan) []tasksvc.Step {
	steps := make([]tasksvc.Step, 0, 4)
	steps = append(steps, tasksvc.Step{
		Name: `执行桌面适配脚本（多发行版自适应）`,
		Fn: func(ctx context.Context, r *tasksvc.Runner) error {
			return stepRunSetupScript(ctx, r, req, plan)
		},
	})
	steps = append(steps,
		tasksvc.Step{Name: `校验 guacd 网关`, Fn: stepEnsureGuacd},
		tasksvc.Step{Name: `启用系统服务并等待就绪`, Fn: stepEnableServices},
		tasksvc.Step{Name: `写入面板配置 [desktop]`, Fn: stepWriteConfig},
	)
	return steps
}

// stepRunSetupScript 落盘内嵌适配脚本并 bash 执行（输出流式写任务日志）。
// 脚本幂等：已装组件自动跳过，可重复执行用于补齐缺失组件；桌面与采集端
// 均已满足且非强制时整步跳过 —— 免一次软件源刷新的网络请求，直接进入
// guacd 校验与配置写入（与逐组件跳过时代的对外行为一致）。
func stepRunSetupScript(ctx context.Context, r *tasksvc.Runner, req desktopdata.SetupRequest, plan *desktopdata.SetupPlan) error {
	if !req.Force && componentInstalled(plan, `x11_desktop`) && componentInstalled(plan, `x11vnc`) {
		r.Logf(`✓ 桌面环境与采集端均已满足，跳过适配脚本`)
		return nil
	}
	path, cleanup, err := materializeSetupScript()
	if err != nil {
		return err
	}
	defer cleanup()
	r.Logf(`$ %s`, desktopSetupScriptDisplay)
	return r.RunStreamed(ctx, desktopSetupScriptArgv(path), nil)
}

// componentInstalled 从预检计划里取某组件已装状态。
func componentInstalled(plan *desktopdata.SetupPlan, key string) bool {
	for _, c := range plan.Components {
		if strings.Compare(c.Key, key) == 0 {
			return c.Installed
		}
	}
	return false
}

// stepEnsureGuacd 校验 guacd 网关就绪。快捷配置不再安装 guacd，三种形态：
//   - 宿主机二进制（apt）：启用 systemd 服务并核对版本；
//   - 应用商店容器：宿主机无二进制但网关地址（[desktop] guacd_addr，默认
//     127.0.0.1:4822）已有监听，直接放行 —— 与 plan 的 guacdReady /
//     状态卡片 checkGuacd 同口径，此前这里 hardcode 默认地址，
//     自定义 guacd_addr 的部署会被误拦；
//   - 两者皆无：报错并引导用户到「应用商店」安装 guacd 应用。
func stepEnsureGuacd(ctx context.Context, r *tasksvc.Runner) error {
	guacdAddr := currentOptions().GuacdAddr
	if !guacdInstalled() {
		if err := waitPort(ctx, guacdAddr, 3*time.Second); err == nil {
			r.Logf(`✓ %s 已有 guacd 在监听（应用商店容器形态），跳过 systemd 启用`, guacdAddr)
			return nil
		}
		return fmt.Errorf(`未检测到 guacd：请先到「应用商店」安装 guacd 应用（远程桌面网关），再重新执行快捷配置`)
	}
	version, known := guacdVersion()
	if known && !guacdVersionSupported(version) {
		// 版本过低不再阻断：升级由商店 / 系统包管理自行决定，先提示后继续
		r.Logf(`⚠ 检测到 guacd %s，低于建议的 1.5.0，远程桌面可能握手失败`, version)
		r.Logf(`  建议在「应用商店」安装 guacd 应用（容器化部署，版本可控），或升级系统包后重试`)
	}
	if known {
		r.Logf(`✓ guacd %s 已就绪，启用 systemd 服务`, version)
	} else {
		r.Logf(`✓ guacd 已安装（版本未知），启用 systemd 服务`)
	}
	if err := runSystemctl(ctx, r, `enable`, `--now`, `guacd`); err != nil {
		return fmt.Errorf(`启用 guacd 服务失败：%w`, err)
	}
	return nil
}

// stepEnableServices 启用显示管理器并等待显示 / 网关就绪。
//
// 显示等待分两段：有显示设备的机器 Xorg 数秒内就绪（首次等待 30s）；未就绪
// 按无头环境补救（装 dummy 虚拟显卡 + 虚拟屏幕配置 + 重启 lightdm，见
// setup_headless.go）后二次等待——补救失败则步骤判失败，任务红显原因，
// 不再出现「任务绿灯但桌面会话不可用」的静默降级。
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
		r.Logf(`✓ lightdm 已启用并启动，等待显示 %s 就绪（最长 %s）`, defaultDisplay, displayWaitInitial)
		if err := waitDisplay(ctx, defaultDisplay, displayWaitInitial); err != nil {
			r.Logf(`⚠ %v，按无头环境补救：安装 dummy 虚拟显卡`, err)
			if err := remedyHeadlessDisplay(ctx, r); err != nil {
				return fmt.Errorf(`显示 %s 未就绪且无头补救失败：%w`, defaultDisplay, err)
			}
			if err := waitDisplay(ctx, defaultDisplay, displayWaitRetry); err != nil {
				return fmt.Errorf(`显示 %s 未就绪（已安装 dummy 虚拟显卡并重启 lightdm）：%v。`+
					`以下是显示链路日志尾部，最常见原因：greeter 不可用、Xorg 配置被其它文件覆盖、`+
					`显卡驱动缺失：
%s`, defaultDisplay, err, displayLogTail())
			}
		}
		r.Logf(`✓ 显示 :0 就绪`)
	}
	// guacd 端口就绪（systemd 或商店容器形态都监听 127.0.0.1:4822）
	if err := waitPort(ctx, `127.0.0.1:4822`, 30*time.Second); err != nil {
		return fmt.Errorf(`等待 guacd 端口 4822 就绪超时（请确认已在「应用商店」安装 guacd 或已启用系统服务）：%w`, err)
	}
	r.Logf(`✓ guacd 端口就绪`)
	return nil
}

// stepWriteConfig 合并写入 [desktop] 并热应用。
func stepWriteConfig(_ context.Context, r *tasksvc.Runner) error {
	path := currentConfigFile()
	if strings.Compare(path, ``) == 0 {
		r.Logf(`⚠ 未检测到面板配置文件（容器 / 环境变量形态），跳过写配置`)
		r.Logf(`请改用 GOPANEL_DESKTOP_* 环境变量或手动编辑配置后重启面板`)
		return nil
	}
	r.Logf(`备份并写入配置：%s`, path)
	if err := mergeDesktopConfig(path, defaultDesktopValues, true); err != nil {
		return fmt.Errorf(`写入 [desktop] 配置失败：%w`, err)
	}
	r.Logf(`✓ 配置已写入，热加载运行参数`)
	applyDesktopConfig()
	return nil
}
