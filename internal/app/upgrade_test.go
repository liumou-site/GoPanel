package app

import (
	"strings"
	"testing"

	upgradedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/upgrade"
	upgradesvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/upgrade"
)

// ---------- -upgrade 参数解析 ----------

func TestParseArgsUpgrade(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"裸 -upgrade", []string{"-upgrade"}, cliOptions{upgradeSet: true}},
		{"裸 --upgrade", []string{"--upgrade"}, cliOptions{upgradeSet: true}},
		{"=check", []string{"-upgrade=check"}, cliOptions{upgradeSet: true, upgrade: "check"}},
		{"=cancel", []string{"-upgrade=cancel"}, cliOptions{upgradeSet: true, upgrade: "cancel"}},
		{"长名 =off", []string{"-update=off"}, cliOptions{upgradeSet: true, upgrade: "off"}},
		{"与其它参数共存", []string{"-c=a.toml", "-upgrade=check"}, cliOptions{config: "a.toml", upgradeSet: true, upgrade: "check"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseArgs(c.args); got != c.want {
				t.Fatalf("parseArgs(%q) = %+v, want %+v", c.args, got, c.want)
			}
		})
	}
}

// upgradeInfoFixture 构造检查结果：让退出码 / 文案用例不必重复拼结构体
func upgradeInfoFixture(hasUpdate bool, downloadURL string) upgradedata.Info {
	info := upgradedata.Info{
		CurrentVersion: `5.0.0`, LatestVersion: `5.0.0`, HasUpdate: hasUpdate,
		Channel: upgradesvc.ChannelStable, Method: upgradesvc.MethodBinary,
		AssetName: `GoPanel-linux-amd64.tar.gz`, DownloadURL: downloadURL,
		Message: `当前已是最新版本`,
	}
	if hasUpdate {
		info.LatestVersion = `9.9.9`
		info.Message = `发现新版本 v9.9.9`
	}
	return info
}

// 命令行 -upgrade 的取值解析：动作归一化、横线别名、环境变量入口与非法值。

func TestUpgradeOptionsOf(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{``, upgradeActionInstall},
		{`on`, upgradeActionInstall},
		{`1`, upgradeActionInstall},
		{`TRUE`, upgradeActionInstall},
		{`install`, upgradeActionInstall},
		{`check`, upgradeActionCheck},
		{`--check`, upgradeActionCheck},
		{`dry-run`, upgradeActionCheck},
		{`off`, upgradeActionCheck},
		{`0`, upgradeActionCheck},
		{`no`, upgradeActionCheck},
		{`cancel`, upgradeActionCancel},
		{`--cancel`, upgradeActionCancel},
		{`abort`, upgradeActionCancel},
		{`unignore`, upgradeActionUnignore},
		{`--unignore`, upgradeActionUnignore},
		{`UNIGNORE`, upgradeActionUnignore},
		{`  CHECK  `, upgradeActionCheck},
	}
	for _, tc := range cases {
		opts, err := upgradeOptionsOf(tc.value)
		if err != nil {
			t.Fatalf("取值 %q 应可解析: %v", tc.value, err)
		}
		if opts.action != tc.want {
			t.Fatalf("取值 %q 应解析为 %s，实际 %s", tc.value, tc.want, opts.action)
		}
	}
}

func TestUpgradeOptionsOfInvalid(t *testing.T) {
	_, err := upgradeOptionsOf(`maybe`)
	if err == nil {
		t.Fatal("非法取值应报错")
	}
	// 报错文案要给出可选值，否则用户不知道能填什么
	for _, hint := range []string{`check`, `cancel`, `unignore`} {
		if !strings.Contains(err.Error(), hint) {
			t.Fatalf("报错文案应提示可选值 %s，实际 %q", hint, err.Error())
		}
	}
}

func TestUpgradeOptionsForCLIWins(t *testing.T) {
	// 命令行显式出现时忽略环境变量
	t.Setenv(envUpgradeFlag, `cancel`)
	opts, err := upgradeOptionsFor(cliOptions{upgradeSet: true, upgrade: `check`})
	if err != nil || opts.action != upgradeActionCheck {
		t.Fatalf("命令行优先，应解析为 check：%+v err=%v", opts, err)
	}
	// 裸 -upgrade（无值）＝ 默认动作
	opts, err = upgradeOptionsFor(cliOptions{upgradeSet: true})
	if err != nil || opts.action != upgradeActionInstall {
		t.Fatalf("裸 -upgrade 应为默认动作：%+v err=%v", opts, err)
	}
}

func TestUpgradeFromEnv(t *testing.T) {
	// GOPANEL_UPGRADE=off → 只检查
	t.Setenv(envUpgradeFlag, `off`)
	t.Setenv(envUpgradeCheckFlag, ``)
	opts, err := upgradeOptionsFor(cliOptions{})
	if err != nil || opts.action != upgradeActionCheck {
		t.Fatalf("GOPANEL_UPGRADE=off 应解析为 check：%+v err=%v", opts, err)
	}
	// GOPANEL_UPGRADE=1 → 检查并下载
	t.Setenv(envUpgradeFlag, `1`)
	opts, err = upgradeOptionsFor(cliOptions{})
	if err != nil || opts.action != upgradeActionInstall {
		t.Fatalf("GOPANEL_UPGRADE=1 应为默认动作：%+v err=%v", opts, err)
	}
	// 仅 GOPANEL_UPGRADE_CHECK=on → 只检查
	t.Setenv(envUpgradeFlag, ``)
	t.Setenv(envUpgradeCheckFlag, `on`)
	opts, err = upgradeOptionsFor(cliOptions{})
	if err != nil || opts.action != upgradeActionCheck {
		t.Fatalf("GOPANEL_UPGRADE_CHECK=on 应解析为 check：%+v err=%v", opts, err)
	}
	// 两者都没有 → 未请求（不进入命令行升级分支）
	t.Setenv(envUpgradeCheckFlag, ``)
	opts, err = upgradeOptionsFor(cliOptions{})
	if err != nil || opts.action != `` {
		t.Fatalf("未设置时应为未请求：%+v err=%v", opts, err)
	}
}

func TestUpgradeExitCode(t *testing.T) {
	latest := upgradeInfoFixture(false, ``)
	if got := upgradeExitCode(latest, false); got != exitUpgradeLatest {
		t.Fatalf("已是最新应返回 0，实际 %d", got)
	}
	if got := upgradeExitCode(latest, true); got != exitUpgradeReady {
		t.Fatalf("已下载升级包应返回 10，实际 %d", got)
	}
	newer := upgradeInfoFixture(true, `https://example.com/x/GoPanel-linux-amd64.tar.gz`)
	if got := upgradeExitCode(newer, false); got != exitUpgradeDeferred {
		t.Fatalf("有新版本未下载应返回 20，实际 %d", got)
	}
	failed := upgradeInfoFixture(false, ``)
	failed.LatestVersion = ``
	if got := upgradeExitCode(failed, false); got != exitUpgradeFailed {
		t.Fatalf("检查失败应返回 1，实际 %d", got)
	}
}

// 被忽略版本的结论行必须给出**可用**的取消忽略命令（回归：
// 曾提示「gopanel -upgrade」，但该命令并无取消忽略动作，形成死循环）。
func TestUpgradeHeadlineIgnoredHintsWorkingCommand(t *testing.T) {
	info := upgradeInfoFixture(true, `https://example.com/pkg.tar.gz`)
	info.Ignored = true
	headline := upgradeHeadline(info, false, nil)
	if !strings.Contains(headline, `-upgrade=unignore`) {
		t.Fatalf("忽略版本的提示应指向 -upgrade=unignore，实际 %q", headline)
	}
	if strings.Contains(headline, "取消忽略：gopanel -upgrade") {
		t.Fatalf("不应再提示无效命令，实际 %q", headline)
	}
}

// TestUpgradeOptionsOfForce 强制重装取值解析：force / reinstall / f 等价，
// 非法取值仍然报错（不影响既有动作）。
func TestUpgradeOptionsOfForce(t *testing.T) {
	for _, v := range []string{`force`, `reinstall`, `f`, `-force`} {
		opts, err := upgradeOptionsOf(v)
		if err != nil || opts.action != upgradeActionForce {
			t.Fatalf("-upgrade=%s 应解析为 force: %+v, err=%v", v, opts, err)
		}
	}
	if _, err := upgradeOptionsOf(`unknown-action`); err == nil {
		t.Fatal("无法识别的取值应报错")
	}
}
