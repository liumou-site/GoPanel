package container

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeFirewallScript 通过 PATH 注入假的 iptables/ip6tables，记录每次调用参数并按需返回链内容。
// 这样可以在不触碰宿主机防火墙的前提下验证规则拼接、规则序号解析与删除顺序。
const fakeFirewallScript = `#!/bin/sh
name=$(basename "$0")
printf '%s|%s\n' "$name" "$*" >> "$FAKE_FW_LOG"
if [ "$FAKE_FW_FAIL" = "1" ]; then
  printf '%s\n' "$FAKE_FW_ERROR" >&2
  exit 1
fi
case " $* " in
  *" -S "*)
    if [ "$name" = "ip6tables" ]; then
      cat "$FAKE_FW_RULES6"
    else
      cat "$FAKE_FW_RULES4"
    fi
    ;;
esac
exit 0
`

// fakeNsenterScript 模拟 nsenter：记录调用并把后续命令交给 PATH 中的假 iptables。
const fakeNsenterScript = `#!/bin/sh
printf 'nsenter|%s\n' "$*" >> "$FAKE_FW_LOG"
if [ "$1" = "-t" ]; then
  shift 4
fi
exec "$@"
`

// installFakeFirewall 安装假防火墙命令，返回调用日志路径。
func installFakeFirewall(t *testing.T, rules4, rules6 string) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), `firewall.log`)
	rules4Path := filepath.Join(dir, `rules4.txt`)
	rules6Path := filepath.Join(dir, `rules6.txt`)
	if err := os.WriteFile(rules4Path, []byte(rules4), 0o600); err != nil {
		t.Fatalf(`写入 IPv4 规则桩失败: %v`, err)
	}
	if err := os.WriteFile(rules6Path, []byte(rules6), 0o600); err != nil {
		t.Fatalf(`写入 IPv6 规则桩失败: %v`, err)
	}
	for _, name := range []string{`iptables`, `ip6tables`} {
		scriptPath := filepath.Join(dir, name)
		if err := os.WriteFile(scriptPath, []byte(fakeFirewallScript), 0o755); err != nil {
			t.Fatalf(`写入假 %s 失败: %v`, name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, `nsenter`), []byte(fakeNsenterScript), 0o755); err != nil {
		t.Fatalf(`写入假 nsenter 失败: %v`, err)
	}
	t.Setenv(`PATH`, dir+string(os.PathListSeparator)+os.Getenv(`PATH`))
	t.Setenv(`FAKE_FW_LOG`, logPath)
	t.Setenv(`FAKE_FW_RULES4`, rules4Path)
	t.Setenv(`FAKE_FW_RULES6`, rules6Path)
	t.Setenv(`FAKE_FW_FAIL`, `0`)
	t.Setenv(`FAKE_FW_ERROR`, ``)
	return logPath
}

// readFakeFirewallLog 读取假防火墙调用日志。
func readFakeFirewallLog(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf(`读取防火墙调用日志失败: %v`, err)
	}
	text := strings.TrimSpace(string(body))
	if strings.Compare(text, ``) == 0 {
		return nil
	}
	return strings.Split(text, "\n")
}

// TestAddEgressRulesArgs 规则必须按容器地址逐条下发，并带 NEW 与稳定备注。
func TestAddEgressRulesArgs(t *testing.T) {
	logPath := installFakeFirewall(t, ``, ``)
	tag := `gopanel-egress:testtag`
	ips := egressIPs{v4: []string{`10.0.0.1`, `10.0.0.2`}, v6: []string{`fd00::1`}}
	if err := addEgressRules(`docker`, 0, tag, ips); err != nil {
		t.Fatalf(`下发规则不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	if len(lines) != 3 {
		t.Fatalf(`应按 2 条 IPv4 + 1 条 IPv6 下发，实际 %d 次: %v`, len(lines), lines)
	}
	want := []struct {
		bin, cidr string
	}{
		{`iptables`, `10.0.0.1/32`},
		{`iptables`, `10.0.0.2/32`},
		{`ip6tables`, `fd00::1/128`},
	}
	for i, exp := range want {
		if !strings.HasPrefix(lines[i], exp.bin+`|`) {
			t.Fatalf(`第 %d 条命令应使用 %s: %s`, i+1, exp.bin, lines[i])
		}
		for _, part := range []string{
			`-w 5 -I DOCKER-USER 1`, `-s ` + exp.cidr,
			`-m conntrack --ctstate NEW`, `--comment ` + tag, `-j DROP`,
		} {
			if !strings.Contains(lines[i], part) {
				t.Fatalf(`第 %d 条命令缺少 %q: %s`, i+1, part, lines[i])
			}
		}
	}
}

// TestAddEgressRulesPrefersIPv4Error IPv4 下发失败时立即返回，不继续写 IPv6。
func TestAddEgressRulesPrefersIPv4Error(t *testing.T) {
	logPath := installFakeFirewall(t, ``, ``)
	t.Setenv(`FAKE_FW_FAIL`, `1`)
	t.Setenv(`FAKE_FW_ERROR`, `permission denied`)
	err := addEgressRules(`docker`, 0, `tag`, egressIPs{v4: []string{`10.0.0.1`}, v6: []string{`fd00::1`}})
	if err == nil || !strings.Contains(err.Error(), `permission denied`) {
		t.Fatalf(`应透出防火墙失败原因: %v`, err)
	}
	if lines := readFakeFirewallLog(t, logPath); len(lines) != 1 {
		t.Fatalf(`失败后不应继续下发 IPv6，实际命令数 %d: %v`, len(lines), lines)
	}
}

// TestRemoveEgressRulesByOrdinal 仅删除备注匹配的规则，且按序号倒序删除避免错位。
func TestRemoveEgressRulesByOrdinal(t *testing.T) {
	rules4 := strings.Join([]string{
		`-P DOCKER-USER ACCEPT`,
		`-A DOCKER-USER -j RETURN`,
		`-A DOCKER-USER -m comment --comment "gopanel-egress:one" -j DROP`,
		`-A DOCKER-USER -m comment --comment other -j DROP`,
		`-A DOCKER-USER -m comment --comment "gopanel-egress:one" -j DROP`,
	}, "\n")
	logPath := installFakeFirewall(t, rules4, ``)
	if err := removeEgressRules(`docker`, 0, `gopanel-egress:one`); err != nil {
		t.Fatalf(`清理规则不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	var deletes []string
	for _, line := range lines {
		if strings.Contains(line, ` -D DOCKER-USER `) {
			deletes = append(deletes, line)
		}
	}
	want := []string{
		`iptables|-w 5 -D DOCKER-USER 4`,
		`iptables|-w 5 -D DOCKER-USER 2`,
	}
	if len(deletes) != len(want) {
		t.Fatalf(`应删除 2 条匹配规则，实际 %d: %v`, len(deletes), deletes)
	}
	for i := range want {
		if strings.Compare(deletes[i], want[i]) != 0 {
			t.Fatalf(`第 %d 次删除 = %q，期望 %q`, i+1, deletes[i], want[i])
		}
	}
}

// TestCleanupOrphanEgressRules 只清理数据库中已无对应策略的规则。
func TestCleanupOrphanEgressRules(t *testing.T) {
	rules4 := strings.Join([]string{
		`-A DOCKER-USER -j RETURN`,
		`-A DOCKER-USER -m comment --comment "gopanel-egress:keep" -j DROP`,
		`-A DOCKER-USER -m comment --comment "gopanel-egress:orphan1" -j DROP`,
		`-A DOCKER-USER -m comment --comment "gopanel-egress:orphan2" -j DROP`,
	}, "\n")
	logPath := installFakeFirewall(t, rules4, ``)
	active := map[string]struct{}{`gopanel-egress:keep`: {}}
	if err := cleanupOrphanHostEgressRules(active); err != nil {
		t.Fatalf(`清理孤儿规则不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	var deletes []string
	for _, line := range lines {
		if strings.Contains(line, ` -D DOCKER-USER `) {
			deletes = append(deletes, line)
		}
	}
	want := []string{
		`iptables|-w 5 -D DOCKER-USER 4`,
		`iptables|-w 5 -D DOCKER-USER 3`,
	}
	if len(deletes) != len(want) {
		t.Fatalf(`应删除 2 条孤儿规则，实际 %d: %v`, len(deletes), deletes)
	}
	for i := range want {
		if strings.Compare(deletes[i], want[i]) != 0 {
			t.Fatalf(`第 %d 次删除 = %q，期望 %q`, i+1, deletes[i], want[i])
		}
	}
}

// TestEnsureFirewallToolsMissing 缺少对应协议命令时必须拒绝下发，不能静默失败。
func TestEnsureFirewallToolsMissing(t *testing.T) {
	t.Setenv(`PATH`, t.TempDir())
	if err := ensureEgressPrerequisites(`docker`, 0, egressIPs{v4: []string{`10.0.0.1`}}); err == nil || !strings.Contains(err.Error(), `iptables`) {
		t.Fatalf(`缺少 iptables 应报错: %v`, err)
	}
	if err := ensureEgressPrerequisites(`docker`, 0, egressIPs{v6: []string{`fd00::1`}}); err == nil || !strings.Contains(err.Error(), `ip6tables`) {
		t.Fatalf(`缺少 ip6tables 应报错: %v`, err)
	}
	if err := ensureEgressPrerequisites(`docker`, 0, egressIPs{}); err != nil {
		t.Fatalf(`无地址时不应检查命令: %v`, err)
	}
}

// TestFirewallChainMissing 链不存在属于可忽略状态，不代表规则同步失败。
func TestFirewallChainMissing(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{fmt.Errorf(`iptables: No chain/target/match by that name.`), true},
		{fmt.Errorf(`Chain 'DOCKER-USER' does not exist`), true},
		{fmt.Errorf(`permission denied`), false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := firewallChainMissing(tc.err); got != tc.want {
			t.Fatalf(`firewallChainMissing(%v) = %v，期望 %v`, tc.err, got, tc.want)
		}
	}
}

// TestRemoveAndCleanupIgnoreMissingChain 宿主未启用 Docker 链时直接跳过，不阻断业务。
func TestRemoveAndCleanupIgnoreMissingChain(t *testing.T) {
	logPath := installFakeFirewall(t, ``, ``)
	t.Setenv(`FAKE_FW_FAIL`, `1`)
	t.Setenv(`FAKE_FW_ERROR`, `iptables: No chain/target/match by that name.`)
	if err := removeEgressRules(`docker`, 0, `tag`); err != nil {
		t.Fatalf(`链不存在时 remove 应跳过: %v`, err)
	}
	if err := cleanupOrphanHostEgressRules(map[string]struct{}{}); err != nil {
		t.Fatalf(`链不存在时 cleanup 应跳过: %v`, err)
	}
	if lines := readFakeFirewallLog(t, logPath); len(lines) != 4 {
		t.Fatalf(`两个命令各查一次 iptables/ip6tables，实际 %d 次: %v`, len(lines), lines)
	}
}

// TestAddNetnsEgressRulesArgs 非 Docker 引擎必须在容器 netns 的 OUTPUT 链下发规则。
func TestAddNetnsEgressRulesArgs(t *testing.T) {
	logPath := installFakeFirewall(t, ``, ``)
	tag := `gopanel-egress:podman`
	ips := egressIPs{v4: []string{`10.88.0.2`}, v6: []string{`fd00::2`}}
	if err := addEgressRules(`podman`, 4242, tag, ips); err != nil {
		t.Fatalf(`netns 下发规则不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	var ns []string
	for _, line := range lines {
		if strings.HasPrefix(line, `nsenter|`) {
			ns = append(ns, line)
		}
	}
	if len(ns) != 2 {
		t.Fatalf(`应通过 nsenter 执行 2 条规则，实际 %d: %v`, len(ns), lines)
	}
	want := []struct {
		bin, cidr string
	}{
		{`iptables`, `10.88.0.2/32`},
		{`ip6tables`, `fd00::2/128`},
	}
	for i, exp := range want {
		prefix := `nsenter|-t 4242 -n -- ` + exp.bin + ` -w 5 -I OUTPUT 1 -s ` + exp.cidr
		if !strings.HasPrefix(ns[i], prefix) {
			t.Fatalf(`第 %d 条 netns 命令前缀异常: %s`, i+1, ns[i])
		}
		for _, part := range []string{`-m conntrack --ctstate NEW`, `--comment ` + tag, `-j DROP`} {
			if !strings.Contains(ns[i], part) {
				t.Fatalf(`第 %d 条 netns 命令缺少 %q: %s`, i+1, part, ns[i])
			}
		}
	}
}

// TestRemoveNetnsEgressRulesByOrdinal netns 规则按 OUTPUT 链序号倒序删除。
func TestRemoveNetnsEgressRulesByOrdinal(t *testing.T) {
	rules4 := strings.Join([]string{
		`-P OUTPUT ACCEPT`,
		`-A OUTPUT -j ACCEPT`,
		`-A OUTPUT -m comment --comment "gopanel-egress:k" -j DROP`,
		`-A OUTPUT -m comment --comment other -j DROP`,
		`-A OUTPUT -m comment --comment "gopanel-egress:k" -j DROP`,
	}, "\n")
	logPath := installFakeFirewall(t, rules4, ``)
	if err := removeEgressRules(`nerdctl`, 4242, `gopanel-egress:k`); err != nil {
		t.Fatalf(`netns 清理规则不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	var deletes []string
	for _, line := range lines {
		if strings.HasPrefix(line, `nsenter|`) && strings.Contains(line, ` -D OUTPUT `) {
			deletes = append(deletes, line)
		}
	}
	want := []string{
		`nsenter|-t 4242 -n -- iptables -w 5 -D OUTPUT 4`,
		`nsenter|-t 4242 -n -- iptables -w 5 -D OUTPUT 2`,
	}
	if len(deletes) != len(want) {
		t.Fatalf(`应删除 2 条 netns 规则，实际 %d: %v`, len(deletes), deletes)
	}
	for i := range want {
		if strings.Compare(deletes[i], want[i]) != 0 {
			t.Fatalf(`第 %d 次 netns 删除 = %q，期望 %q`, i+1, deletes[i], want[i])
		}
	}
}

// TestEnsureEgressPrerequisitesNetns nsenter 缺失时必须在非 Docker 引擎上拒绝下发。
func TestEnsureEgressPrerequisitesNetns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, `iptables`), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf(`写入假 iptables 失败: %v`, err)
	}
	t.Setenv(`PATH`, dir)
	err := ensureEgressPrerequisites(`kiri`, 4242, egressIPs{v4: []string{`10.0.0.1`}})
	if err == nil || !strings.Contains(err.Error(), `nsenter`) {
		t.Fatalf(`缺少 nsenter 应报错: %v`, err)
	}
}
