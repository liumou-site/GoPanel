// setup_plan_test.go 快捷配置预检的 guacd 判定口径：与状态卡片 / 任务层一致。
//
// 回归背景：guacd 以「应用商店容器」形态部署时（宿主机无二进制、仅网关地址
// 有监听），状态卡片 checkGuacd 按可达性判绿，而 plan 曾只认宿主机二进制
// （guacdInstalled），组件仍显示「待安装」—— 用户可见的口径分裂。
// 修复后 plan 与任务层统一走 guacdReady（二进制存在或网关地址可达）。
package desktop

import (
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

// listenLocal 起一个临时 TCP 监听模拟「应用商店容器形态」的网关端口，
// 返回地址；监听随测试结束自动关闭。
func listenLocal(t *testing.T) string {
	t.Helper()
	l, err := net.Listen(`tcp`, `127.0.0.1:0`)
	if err != nil {
		t.Fatalf("起临时监听失败: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() }) //nolint:gosec // 临时测试监听，关闭错误无意义
	return l.Addr().String()
}

// planComponent 取 plan 组件清单里的指定项。
func planComponent(t *testing.T, plan *desktopdata.SetupPlan, key string) *desktopdata.SetupComponent {
	t.Helper()
	for i := range plan.Components {
		if strings.Compare(plan.Components[i].Key, key) == 0 {
			return &plan.Components[i]
		}
	}
	t.Fatalf("plan 组件清单缺少 %s 项", key)
	return nil
}

// planGuacd 取 plan 组件清单里的 guacd 项。
func planGuacd(t *testing.T, plan *desktopdata.SetupPlan) *desktopdata.SetupComponent {
	return planComponent(t, plan, `guacd`)
}

func TestSetupPlanGuacdReadyViaListener(t *testing.T) {
	origin := currentOptions()
	defer Configure(origin)

	// 容器形态：网关地址有监听（宿主机有没有 guacd 二进制均应判已满足）
	addr := listenLocal(t)
	Configure(Options{GuacdAddr: addr})
	plan := SetupPlanNow(desktopdata.SetupRequest{})
	if !planGuacd(t, plan).Installed {
		t.Errorf("网关地址 %s 已监听，plan 的 guacd 组件应判「已满足」", addr)
	}
	for _, w := range plan.Warnings {
		if strings.Contains(w, `guacd`) {
			t.Errorf("guacd 已就绪，plan 不应再追加 guacd 引导告警，实际: %s", w)
		}
	}
}

func TestSetupPlanGuacdMissing(t *testing.T) {
	if guacdInstalled() {
		t.Skip("宿主机装有 guacd 二进制，未满足分支无法在本机断言")
	}
	origin := currentOptions()
	defer Configure(origin)

	// 两者皆无：判「待安装」，且追加商店引导告警（含实际网关地址便于排障）
	Configure(Options{GuacdAddr: `127.0.0.1:1`})
	plan := SetupPlanNow(desktopdata.SetupRequest{})
	if planGuacd(t, plan).Installed {
		t.Errorf("无二进制且网关地址无监听，plan 的 guacd 组件不应判「已满足」")
	}
	found := false
	for _, w := range plan.Warnings {
		if strings.Contains(w, `guacd`) {
			found = true
			if !strings.Contains(w, `127.0.0.1:1`) {
				t.Errorf("guacd 引导告警应带上网关地址便于排障，实际: %s", w)
			}
		}
	}
	if !found {
		t.Errorf("guacd 未就绪时 plan 应追加商店引导告警")
	}
}

// TestSetupPlanCommandsNotNil 回归背景：guacd 组件没有安装命令，Go 的 nil 切片
// 序列化成 `"commands": null`，前端快捷配置弹窗对已安装的 guacd 渲染
// `commands.join` 时直接抛 TypeError，整个弹窗白屏。plan 的每个组件 commands
// 必须是非 nil 数组（空命令 = 空数组）。
func TestSetupPlanCommandsNotNil(t *testing.T) {
	plan := SetupPlanNow(desktopdata.SetupRequest{})
	if len(plan.Components) == 0 {
		t.Fatal("plan 应包含组件清单")
	}
	for _, c := range plan.Components {
		if c.Commands == nil {
			t.Errorf("组件 %s 的 commands 应为空数组而非 null", c.Key)
		}
	}
	// JSON 契约层面再验一次：序列化结果不得出现 "commands":null
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("序列化 plan 失败: %v", err)
	}
	if strings.Contains(string(data), `"commands":null`) {
		t.Fatalf("plan JSON 不应包含 null commands: %s", data)
	}
}

// TestSetupPlanScriptCommands 桌面与采集端组件的命令口径应指向面板代执行的
// 适配脚本（同一份脚本调用口径）；guacd 由商店提供，不展示安装命令。
func TestSetupPlanScriptCommands(t *testing.T) {
	plan := SetupPlanNow(desktopdata.SetupRequest{})
	for _, key := range []string{`x11_desktop`, `x11vnc`} {
		c := planComponent(t, plan, key)
		if len(c.Commands) != 1 || !strings.Contains(c.Commands[0], `desktop-setup-x11.sh`) {
			t.Errorf("组件 %s 的命令应展示适配脚本调用口径: %v", key, c.Commands)
		}
		if !strings.Contains(c.Commands[0], `--no-services`) || !strings.Contains(c.Commands[0], `--no-guacd-check`) {
			t.Errorf("脚本调用口径应带上面板自管步骤的跳过参数: %v", c.Commands)
		}
	}
	if guacd := planGuacd(t, plan); len(guacd.Commands) != 0 {
		t.Errorf("guacd 由商店提供，不应有安装命令: %v", guacd.Commands)
	}
}

// TestSetupPlanSupportedMatchesEnvironment 支持判定与环境一致：root + bash +
// 任一适配脚本支持的包管理器时 supported 必须为 true（多发行版口径，不再
// 限定 Debian 系）；缺任一条件时必须给出可操作的原因。
func TestSetupPlanSupportedMatchesEnvironment(t *testing.T) {
	plan := SetupPlanNow(desktopdata.SetupRequest{})
	expect := os.Geteuid() == 0 && lookPathOK(`bash`) && hasAnyPackageManager()
	if plan.Supported != expect {
		t.Fatalf("supported = %v，与环境判定 %v 不符（reason: %s）", plan.Supported, expect, plan.Reason)
	}
	if !plan.Supported && strings.Compare(plan.Reason, ``) == 0 {
		t.Fatal("不支持时必须给出原因（按钮禁用文案来源）")
	}
}
