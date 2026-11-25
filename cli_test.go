// cli_test.go 面板入口参数解析测试（parseArgs 位于根 main.go）。
//
// 从 internal/app 迁移：传参解析是入口 main.go 的职责，测试跟随实现；
// internal/app 内保留的 Options 消费测试（entryOptionsOf / passwordOptionsOf 等）
// 不在此文件。
package main

import (
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/app"
)

// ---------- 启动参数解析 ----------

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"空参数", nil, app.Options{}},
		{"-c 短参数", []string{"-c=config/config.toml"}, app.Options{Config: "config/config.toml"}},
		{"-config 长参数", []string{"-config=config/config.yaml"}, app.Options{Config: "config/config.yaml"}},
		{"--config 双横线", []string{"--config=/etc/gopanel.toml"}, app.Options{Config: "/etc/gopanel.toml"}},
		{"值两侧空白剔除", []string{"-c=  /tmp/a.toml  "}, app.Options{Config: "/tmp/a.toml"}},
		{"-version", []string{"-version"}, app.Options{Version: true}},
		{"--version", []string{"--version"}, app.Options{Version: true}},
		{"-v", []string{"-v"}, app.Options{Version: true}},
		{"-v=1", []string{"-v=1"}, app.Options{Version: true}},
		{"-v=true", []string{"-v=true"}, app.Options{Version: true}},
		{"-v=on", []string{"-v=on"}, app.Options{Version: true}},
		{"-v=0 视为版本号而非开关", []string{"-v=0"}, app.Options{}},
		{"-v=v5.4.0 视为版本号", []string{"-v=v5.4.0"}, app.Options{}},
		{"-help", []string{"-help"}, app.Options{Help: true}},
		{"--help", []string{"--help"}, app.Options{Help: true}},
		{"-h", []string{"-h"}, app.Options{Help: true}},
		{"help 子命令", []string{"help"}, app.Options{Help: true}},
		{"空格分隔写法被忽略", []string{"-c", "config/config.toml"}, app.Options{}},
		{"遗留裸参数被忽略", []string{"-host", "0.0.0.0", "12395"}, app.Options{}},
		{"空字符串参数跳过", []string{"", "   "}, app.Options{}},
		{"混合参数", []string{"-p", "12395", "-c=/tmp/x.toml", "-version"}, app.Options{Config: "/tmp/x.toml", Version: true, Port: 12395, PortSet: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// 裸词子命令（不带横线）必须与 -键名 形式等价。
//
// 回归背景：`gopanel uninstall` 曾因裸词没有 `=` 而落进「未找到等号」分支
// 被静默忽略，进程继续走完整启动流程（连库 + 迁移 + 监听端口），
// 最终报出与卸载毫无关系的 `bind: address already in use`。
// 这组用例锁死「裸词子命令必须被识别」这一行为。
func TestParseArgsBareSubcommands(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"uninstall", []string{"uninstall"}, app.Options{Uninstall: true}},
		{"install", []string{"install"}, app.Options{Install: true}},
		{"status", []string{"status"}, app.Options{ServiceAct: "status"}},
		{"start", []string{"start"}, app.Options{ServiceAct: "start"}},
		{"stop", []string{"stop"}, app.Options{ServiceAct: "stop"}},
		{"restart", []string{"restart"}, app.Options{ServiceAct: "restart"}},
		{"service status", []string{"service", "status"}, app.Options{ServiceAct: "status"}},
		{"version", []string{"version"}, app.Options{Version: true}},
		{"upgrade", []string{"upgrade"}, app.Options{UpgradeSet: true}},
		{"entry", []string{"entry"}, app.Options{Entry: true}},
		{"reset-entry", []string{"reset-entry"}, app.Options{Reset: true}},
		{"reset-password", []string{"reset-password"}, app.Options{ResetPW: true}},
		{"-service 缺动作名标记非法", []string{"-service"}, app.Options{ServiceInvalid: true}},
		{"裸词 service 缺动作名同样标记非法", []string{"service"}, app.Options{ServiceInvalid: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// 服务管理命令一旦被识别，run() 必须在配置加载与数据库初始化之前返回：
// 卸载时面板往往正在运行（端口被占），若顺序颠倒就会以
// `bind: address already in use` 失败而根本走不到卸载逻辑。
func TestServiceCommandRecognizedBeforeStartup(t *testing.T) {
	for _, args := range [][]string{
		{"uninstall"},
		{"-uninstall"},
		{"status"},
		{"-service", "restart"},
	} {
		opts := parseArgs(args)
		if !(opts.Install || opts.Uninstall || opts.ServiceAct != "" || opts.ServiceInvalid) {
			t.Fatalf("parseArgs(%q) 未命中服务管理分支: %+v", args, opts)
		}
	}
}

// ---------- 端口参数（-p / --port） ----------

// 端口参数：三种传值写法等价；非法值必须标记 PortInvalid（main() 退出码 2），
// 不能静默忽略——否则「改端口」看起来成功实则没生效。
// 注意 Port 字段仅显式传参时非零：默认值链（env → 12395）在 flag 定义处完成，
// 未传参时端口由 config.Load 按「env > 配置文件 > 默认」解析，与本结构无关。
func TestParseArgsPort(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"-p=8080", []string{"-p=8080"}, app.Options{Port: 8080, PortSet: true}},
		{"-port=8080", []string{"-port=8080"}, app.Options{Port: 8080, PortSet: true}},
		{"--port=8080", []string{"--port=8080"}, app.Options{Port: 8080, PortSet: true}},
		{"-p 8080 空格写法", []string{"-p", "8080"}, app.Options{Port: 8080, PortSet: true}},
		{"-port 8080 空格写法", []string{"-port", "8080"}, app.Options{Port: 8080, PortSet: true}},
		{"与 -version 组合", []string{"-p=8080", "-version"}, app.Options{Version: true, Port: 8080, PortSet: true}},
		{"下边界 1", []string{"-p=1"}, app.Options{Port: 1, PortSet: true}},
		{"上边界 65535", []string{"-p=65535"}, app.Options{Port: 65535, PortSet: true}},
		{"0 越界", []string{"-p=0"}, app.Options{Port: 0, PortSet: true, PortInvalid: true}},
		{"65536 越界", []string{"-p=65536"}, app.Options{Port: 65536, PortSet: true, PortInvalid: true}},
		{"非数字", []string{"-p=abc"}, app.Options{PortInvalid: true}},
		{"末尾缺值", []string{"-p"}, app.Options{PortInvalid: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// 端口显式传参覆盖环境变量（临时调试语义）：env 只作 flag 默认值，
// parseArgs 层面体现为 PortSet / Port 记录显式值；生效链路在 main() 注入。
// 这里顺带验证 env 非法时不影响解析（告警回落默认发生在 envPortDefault）。
func TestParseArgsPortIgnoresEnvGarbage(t *testing.T) {
	t.Setenv("GOPANEL_PORT", "not-a-port")
	opts := parseArgs([]string{"-p=8080"})
	if !opts.PortSet || opts.Port != 8080 || opts.PortInvalid {
		t.Fatalf("显式传参应覆盖非法环境变量: %+v", opts)
	}
}

// ---------- 安全入口选项（-se / -sr） ----------

func TestParseArgsEntryFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"裸 -se", []string{"-se"}, app.Options{Entry: true}},
		{"双横线 --se", []string{"--se"}, app.Options{Entry: true}},
		// pflag 迁移修正：-entry 是文档化的 -se 别名（`-se, -entry[=URL]`），
		// 旧解析器裸写不识别（仅 = 传值形式生效），属实现缺陷；现与文档对齐
		{"-entry 长名", []string{"-entry"}, app.Options{Entry: true}},
		{"-entry=1", []string{"-entry=1"}, app.Options{Entry: true}},
		{"-se=URL 作为站点前缀", []string{"-se=https://panel.example.com"}, app.Options{Entry: true, BaseURL: "https://panel.example.com"}},
		{"裸 -sr", []string{"-sr"}, app.Options{Reset: true}},
		{"--sr", []string{"--sr"}, app.Options{Reset: true}},
		{"-reset-entry=on 视为开关", []string{"-reset-entry=on"}, app.Options{Reset: true}},
		{"-reset-entry=host:port 作为站点前缀", []string{"-reset-entry=panel:8443"}, app.Options{Reset: true, BaseURL: "panel:8443"}},
		{"-se 与 -c 混合", []string{"-c=/tmp/a.toml", "-se"}, app.Options{Config: "/tmp/a.toml", Entry: true}},
		{"-se 与 -version 混合（版本优先由 run 判定）", []string{"-version", "-se"}, app.Options{Version: true, Entry: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// ---------- 密码重置（-rp） ----------

func TestParseArgsResetPassword(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"裸 -rp", []string{"-rp"}, app.Options{ResetPW: true}},
		{"裸 --rp", []string{"--rp"}, app.Options{ResetPW: true}},
		{"指定新密码", []string{"-rp=NewPass123"}, app.Options{ResetPW: true, ResetPWValue: "NewPass123"}},
		{"长名指定新密码", []string{"-reset-password=NewPass123"}, app.Options{ResetPW: true, ResetPWValue: "NewPass123"}},
		{"用户名加密码", []string{"-rp=admin:NewPass123"}, app.Options{ResetPW: true, ResetPWValue: "admin:NewPass123"}},
		{"布尔值视为裸参数", []string{"-rp=on"}, app.Options{ResetPW: true}},
		{"其他参数不受影响", []string{"-c=a.toml", "-rp"}, app.Options{Config: "a.toml", ResetPW: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// ---------- 节点接入（-node-join / -node-address） ----------

// TestParseArgsNodeJoin 接入命令的参数解析：
// 只接受 `=` 传值；写成空格分隔时必须被识别为「用法错误」而不是静默忽略。
// （nodeJoinRequested / 实际接入动作在 internal/app，另有消费侧测试。）
func TestParseArgsNodeJoin(t *testing.T) {
	opts := parseArgs([]string{`-node-join=http://10.0.0.1:12395`})
	if opts.NodeJoin != `http://10.0.0.1:12395` {
		t.Fatalf("参数解析错误: %+v", opts)
	}
	if opts.NodeJoinInvalid {
		t.Fatalf("应识别为接入请求且无用法错误: %+v", opts)
	}

	// 裸写（空格分隔）：地址含冒号与斜杠，只能 `=` 传值 —— 必须报用法错误
	bare := parseArgs([]string{`-node-join`, `http://10.0.0.1:12395`})
	if !bare.NodeJoinInvalid {
		t.Fatal("裸 -node-join 应被标记为用法错误")
	}
	if bare.NodeJoin != `` {
		t.Fatal("裸写不应构成接入请求（否则会带着空参数往下走）")
	}

	// -node-address 可选：显式指定主节点访问本机的地址
	withAddr := parseArgs([]string{`-node-join=http://10.0.0.1:12395`, `-node-address=http://10.0.0.2:12395`})
	if withAddr.NodeJoinAddress != `http://10.0.0.2:12395` {
		t.Fatalf("-node-address 解析错误: %+v", withAddr)
	}
	if withAddr.NodeJoinInvalid {
		t.Fatal("带两个参数应构成接入请求")
	}

	// 只给 -node-address：同样构成请求（缺 join，由命令层报用法错误）
	onlyAddr := parseArgs([]string{`-node-address=http://10.0.0.2:12395`})
	if onlyAddr.NodeJoinAddress != `http://10.0.0.2:12395` {
		t.Fatalf("-node-address 解析错误: %+v", onlyAddr)
	}
	// 裸写 -node-address（缺值）：用法错误
	if !parseArgs([]string{`-node-address`}).NodeJoinInvalid {
		t.Fatal("裸 -node-address 应被标记为用法错误")
	}
}

// ---------- 宿主机终端安全码（-rsc） ----------

// TestParseArgsResetSecurityCode -rsc 的四种写法与「未涉及」分支。
func TestParseArgsResetSecurityCode(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		want  bool
		value string
	}{
		{`裸 -rsc 清除`, []string{`-rsc`}, true, ``},
		{`-rsc=<新码>`, []string{`-rsc=my-code-1`}, true, `my-code-1`},
		{`裸词 rsc`, []string{`rsc`}, true, ``},
		{`长别名带值`, []string{`-reset-security-code=abc12345`}, true, `abc12345`},
		{`无关参数`, []string{`-version`}, false, ``},
	}
	for _, tc := range cases {
		opts := parseArgs(tc.args)
		if opts.ResetCode != tc.want {
			t.Errorf("%s: ResetCode = %v, want %v", tc.name, opts.ResetCode, tc.want)
		}
		if opts.ResetCodeValue != tc.value {
			t.Errorf("%s: ResetCodeValue = %q, want %q", tc.name, opts.ResetCodeValue, tc.value)
		}
	}
}

// ---------- 更新检查（-upgrade） ----------

func TestParseArgsUpgrade(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want app.Options
	}{
		{"裸 -upgrade", []string{"-upgrade"}, app.Options{UpgradeSet: true}},
		{"裸 --upgrade", []string{"--upgrade"}, app.Options{UpgradeSet: true}},
		{"=check", []string{"-upgrade=check"}, app.Options{UpgradeSet: true, Upgrade: "check"}},
		{"=cancel", []string{"-upgrade=cancel"}, app.Options{UpgradeSet: true, Upgrade: "cancel"}},
		{"长名 =off", []string{"-update=off"}, app.Options{UpgradeSet: true, Upgrade: "off"}},
		{"与其它参数共存", []string{"-c=a.toml", "-upgrade=check"}, app.Options{Config: "a.toml", UpgradeSet: true, Upgrade: "check"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}
