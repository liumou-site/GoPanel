package app

// install_firewall_test.go 安装期防火墙步骤的纯逻辑测试：
// 端口解析回退与「探测 → 查重 → 放行」流程（探测与输出经包级变量替换，
// 不发真实防火墙命令）。

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
	firewallsvc "cnb.cool/liumou178/GoPanel/internal/service/firewall"
)

// fakeFirewallManager 可编程的防火墙实现：记录 List 查询与 Add 入参，
// 按 listRules / listErr / addErr 脚本返回。
type fakeFirewallManager struct {
	listQuery *firewallsvc.RuleQuery
	listRules []*firewalldata.Rule
	listErr   error
	addOpts   []*firewallsvc.CreateRuleOption
	addErr    error
}

func (f *fakeFirewallManager) Kind() firewallsvc.Backend { return firewallsvc.BackendFirewalld }

func (f *fakeFirewallManager) probe() *firewalldata.Status { return nil }

func (f *fakeFirewallManager) List(q *firewallsvc.RuleQuery) ([]*firewalldata.Rule, error) {
	f.listQuery = q
	return f.listRules, f.listErr
}

func (f *fakeFirewallManager) Add(opt *firewallsvc.CreateRuleOption) error {
	f.addOpts = append(f.addOpts, opt)
	return f.addErr
}

func (f *fakeFirewallManager) Remove(*firewalldata.Rule) error { return nil }
func (f *fakeFirewallManager) Enable() error                   { return nil }
func (f *fakeFirewallManager) Disable() error                  { return nil }
func (f *fakeFirewallManager) Restart() error                  { return nil }

// 编译期防漂移：fake 必须始终满足安装期的最小能力集。
var _ firewallPortManager = (*fakeFirewallManager)(nil)

// stubDetect 替换探测入口为固定实现，测试结束自动还原；err 非空时探测失败。
func stubDetect(t *testing.T, fake *fakeFirewallManager, err error) {
	t.Helper()
	prev := installDetectBackend
	installDetectBackend = func(*firewallsvc.Runner) (firewallPortManager, error) {
		if err != nil {
			return fake, err
		}
		return fake, nil
	}
	t.Cleanup(func() { installDetectBackend = prev })
}

// stubInstallOut 替换安装输出为内存缓冲，返回读取函数（测试结束自动还原）。
func stubInstallOut(t *testing.T) func() string {
	t.Helper()
	var buf strings.Builder
	prev := installOut
	installOut = &buf
	t.Cleanup(func() { installOut = prev })
	return buf.String
}

// TestResolvePanelPort 端口解析：环境变量生效、配置文件生效、坏配置回退默认值。
func TestResolvePanelPort(t *testing.T) {
	// 环境变量优先（无配置文件，纯 env 形态）
	t.Setenv(`GOPANEL_SERVER_PORT`, `18080`)
	t.Setenv(`GOPANEL_CONFIG`, filepath.Join(t.TempDir(), `missing.toml`))
	if got := resolvePanelPort(); got != 18080 {
		t.Fatalf("GOPANEL_SERVER_PORT 应生效，实际 %d", got)
	}

	// 配置文件里的端口
	cfgFile := filepath.Join(t.TempDir(), `config.toml`)
	if err := os.WriteFile(cfgFile, []byte("[server]\nport = 22222\n"), 0o600); err != nil {
		t.Fatalf("写配置失败: %v", err)
	}
	t.Setenv(`GOPANEL_SERVER_PORT`, ``)
	t.Setenv(`GOPANEL_CONFIG`, cfgFile)
	if got := resolvePanelPort(); got != 22222 {
		t.Fatalf("配置文件端口应生效，实际 %d", got)
	}

	// 配置解析失败：回退默认值，不影响安装
	if err := os.WriteFile(cfgFile, []byte("[server"), 0o600); err != nil {
		t.Fatalf("写坏配置失败: %v", err)
	}
	if got := resolvePanelPort(); got != defaultPanelPort {
		t.Fatalf("坏配置应回退默认端口，实际 %d", got)
	}
}

// TestOpenPanelPortAddsRuleWhenMissing 未放行时补一条 allow/tcp 入站规则（带备注）。
func TestOpenPanelPortAddsRuleWhenMissing(t *testing.T) {
	fake := &fakeFirewallManager{}
	stubDetect(t, fake, nil)
	readOut := stubInstallOut(t)

	openPanelPort()

	if fake.listQuery == nil || strings.Compare(fake.listQuery.Port, `12395`) != 0 ||
		strings.Compare(fake.listQuery.Action, string(firewallsvc.ActionAllow)) != 0 ||
		strings.Compare(fake.listQuery.Protocol, `tcp`) != 0 {
		t.Fatalf("查重应按 allow/tcp/12395 过滤，实际 %+v", fake.listQuery)
	}
	if len(fake.addOpts) != 1 {
		t.Fatalf("应补一条放行规则，实际 %d 条", len(fake.addOpts))
	}
	opt := fake.addOpts[0]
	if strings.Compare(opt.Port, `12395`) != 0 || strings.Compare(opt.Protocol, `tcp`) != 0 ||
		strings.Compare(opt.Action, string(firewallsvc.ActionAllow)) != 0 ||
		strings.Compare(opt.Direction, string(firewallsvc.DirectionIn)) != 0 || strings.Compare(opt.Remark, ``) == 0 {
		t.Fatalf("放行规则参数不符合预期: %+v", opt)
	}
	if !strings.Contains(readOut(), `放行面板端口`) {
		t.Fatalf("输出应告知放行成功，实际 %q", readOut())
	}
}

// TestOpenPanelPortSkipsWhenAlreadyAllowed 规则已存在（重装 / 升级）时不重复写入。
func TestOpenPanelPortSkipsWhenAlreadyAllowed(t *testing.T) {
	fake := &fakeFirewallManager{listRules: []*firewalldata.Rule{{
		Action: `allow`, Direction: `in`, Protocol: `tcp`, Port: `12395`,
	}}}
	stubDetect(t, fake, nil)
	readOut := stubInstallOut(t)

	openPanelPort()

	if len(fake.addOpts) != 0 {
		t.Fatalf("规则已存在时不应再写入，实际 %+v", fake.addOpts)
	}
	if !strings.Contains(readOut(), `跳过`) {
		t.Fatalf("输出应说明已放行跳过，实际 %q", readOut())
	}
}

// TestOpenPanelPortSkipsWhenNoFirewall 未检测到防火墙 / 未启用时跳过且不报错。
func TestOpenPanelPortSkipsWhenNoFirewall(t *testing.T) {
	fake := &fakeFirewallManager{}
	stubDetect(t, fake, errors.New(`ufw 未启用，当前无入站拦截`))
	readOut := stubInstallOut(t)

	openPanelPort()

	if len(fake.addOpts) != 0 {
		t.Fatalf("无防火墙时不应写规则，实际 %+v", fake.addOpts)
	}
	if !strings.Contains(readOut(), `跳过防火墙配置`) {
		t.Fatalf("输出应说明跳过原因，实际 %q", readOut())
	}
}

// TestOpenPanelPortAddFailureNonFatal 放行命令失败只告警，不 panic、不阻断（安装语义）。
func TestOpenPanelPortAddFailureNonFatal(t *testing.T) {
	fake := &fakeFirewallManager{addErr: errors.New(`权限不足`)}
	stubDetect(t, fake, nil)
	readOut := stubInstallOut(t)

	openPanelPort()

	if !strings.Contains(readOut(), `告警`) || !strings.Contains(readOut(), `权限不足`) {
		t.Fatalf("失败应输出告警与原因，实际 %q", readOut())
	}
}
