package app

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain 接入 goleak：本包有多处常驻协程（watch / boot），
// 测试结束后残留的 goroutine 会让本包测试直接失败，而不是留到线上靠 pprof 观察。
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// 包级常驻单例：进程存活期不退出的后台任务，不属于测试泄漏。
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/bastion.auditWorker"),
		goleak.IgnoreTopFunction("cnb.cool/liumou178/GoPanel/internal/service/database.(*terminalSessionRegistry).reapLoop"),
	)
}

// ---------- 启动参数解析 ----------

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"空参数", nil, cliOptions{}},
		{"-c 短参数", []string{"-c=config/config.toml"}, cliOptions{config: "config/config.toml"}},
		{"-config 长参数", []string{"-config=config/config.yaml"}, cliOptions{config: "config/config.yaml"}},
		{"--config 双横线", []string{"--config=/etc/gopanel.toml"}, cliOptions{config: "/etc/gopanel.toml"}},
		{"值两侧空白剔除", []string{"-c=  /tmp/a.toml  "}, cliOptions{config: "/tmp/a.toml"}},
		{"-version", []string{"-version"}, cliOptions{version: true}},
		{"--version", []string{"--version"}, cliOptions{version: true}},
		{"-v", []string{"-v"}, cliOptions{version: true}},
		{"-v=1", []string{"-v=1"}, cliOptions{version: true}},
		{"-v=true", []string{"-v=true"}, cliOptions{version: true}},
		{"-v=on", []string{"-v=on"}, cliOptions{version: true}},
		{"-v=0 视为版本号而非开关", []string{"-v=0"}, cliOptions{}},
		{"-v=v5.4.0 视为版本号", []string{"-v=v5.4.0"}, cliOptions{}},
		{"-help", []string{"-help"}, cliOptions{help: true}},
		{"--help", []string{"--help"}, cliOptions{help: true}},
		{"-h", []string{"-h"}, cliOptions{help: true}},
		{"help 子命令", []string{"help"}, cliOptions{help: true}},
		{"空格分隔写法被忽略", []string{"-c", "config/config.toml"}, cliOptions{}},
		{"遗留裸参数被忽略", []string{"-p", "12395", "-host", "0.0.0.0"}, cliOptions{}},
		{"空字符串参数跳过", []string{"", "   "}, cliOptions{}},
		{"混合参数", []string{"-p", "12395", "-c=/tmp/x.toml", "-version"}, cliOptions{config: "/tmp/x.toml", version: true}},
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
		want cliOptions
	}{
		{"uninstall", []string{"uninstall"}, cliOptions{uninstall: true}},
		{"install", []string{"install"}, cliOptions{install: true}},
		{"status", []string{"status"}, cliOptions{serviceAct: "status"}},
		{"start", []string{"start"}, cliOptions{serviceAct: "start"}},
		{"stop", []string{"stop"}, cliOptions{serviceAct: "stop"}},
		{"restart", []string{"restart"}, cliOptions{serviceAct: "restart"}},
		{"service status", []string{"service", "status"}, cliOptions{serviceAct: "status"}},
		{"version", []string{"version"}, cliOptions{version: true}},
		{"upgrade", []string{"upgrade"}, cliOptions{upgradeSet: true}},
		{"entry", []string{"entry"}, cliOptions{entry: true}},
		{"reset-entry", []string{"reset-entry"}, cliOptions{reset: true}},
		{"reset-password", []string{"reset-password"}, cliOptions{resetPW: true}},
		{"-service 缺动作名标记非法", []string{"-service"}, cliOptions{serviceInvalid: true}},
		{"裸词 service 缺动作名同样标记非法", []string{"service"}, cliOptions{serviceInvalid: true}},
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
		if !(opts.install || opts.uninstall || opts.serviceAct != "" || opts.serviceInvalid) {
			t.Fatalf("parseArgs(%q) 未命中服务管理分支: %+v", args, opts)
		}
	}
}
