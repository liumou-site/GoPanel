// egress_iptables.go 容器出站隔离的宿主机防火墙操作。
//
// 规则位置：DOCKER-USER 链（Docker 在 FORWARD 中保留给用户的链，重启 Docker
// 不会清空该链中的自定义规则，但 daemon 重启/宿主重启后仍由服务层对账）。
// 仅匹配源地址=容器 IP 且 conntrack 状态为 NEW 的包，ESTABLISHED/RELATED 放行，
// 因此外部访问映射端口的回包不受影响。
package container

import (
	"bytes"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

const (
	egressFirewallChain = `DOCKER-USER`
	egressFirewallWait  = `5`
)

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func addEgressRules(tag string, ips egressIPs) error {
	if len(ips.v4) > 0 {
		if err := addEgressRulesFor(`iptables`, tag, ips.v4, `/32`); err != nil {
			return err
		}
	}
	if len(ips.v6) > 0 {
		if err := addEgressRulesFor(`ip6tables`, tag, ips.v6, `/128`); err != nil {
			return err
		}
	}
	return nil
}

func addEgressRulesFor(bin, tag string, ips []string, suffix string) error {
	for _, ip := range ips {
		args := []string{
			`-w`, egressFirewallWait,
			`-I`, egressFirewallChain, `1`,
			`-s`, ip + suffix,
			`-m`, `conntrack`, `--ctstate`, `NEW`,
			`-m`, `comment`, `--comment`, tag,
			`-j`, `DROP`,
		}
		if err := runFirewall(bin, args...); err != nil {
			return err
		}
	}
	return nil
}

func removeEgressRules(tag string) error {
	for _, bin := range []string{`iptables`, `ip6tables`} {
		if !commandExists(bin) {
			continue
		}
		nums, err := egressRuleNumbers(bin, tag)
		if err != nil {
			if firewallChainMissing(err) {
				continue
			}
			return err
		}
		if err := deleteFirewallRules(bin, nums); err != nil {
			return err
		}
	}
	return nil
}

func cleanupOrphanEgressRules(active map[string]struct{}) error {
	for _, bin := range []string{`iptables`, `ip6tables`} {
		if !commandExists(bin) {
			continue
		}
		entries, err := listEgressRules(bin)
		if err != nil {
			if firewallChainMissing(err) {
				continue
			}
			return err
		}
		var orphan []int
		for _, entry := range entries {
			if _, ok := active[entry.tag]; !ok {
				orphan = append(orphan, entry.num)
			}
		}
		if err := deleteFirewallRules(bin, orphan); err != nil {
			return err
		}
	}
	return nil
}

type egressRuleEntry struct {
	num int
	tag string
}

func egressRuleNumbers(bin, tag string) ([]int, error) {
	lines, err := listFirewallChain(bin)
	if err != nil {
		return nil, err
	}
	var nums []int
	ordinal := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `-A `+egressFirewallChain+` `) {
			continue
		}
		ordinal++
		if strings.Contains(line, tag) {
			nums = append(nums, ordinal)
		}
	}
	return nums, nil
}

func listEgressRules(bin string) ([]egressRuleEntry, error) {
	lines, err := listFirewallChain(bin)
	if err != nil {
		return nil, err
	}
	var entries []egressRuleEntry
	ordinal := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `-A `+egressFirewallChain+` `) {
			continue
		}
		ordinal++
		tag := extractEgressTag(line)
		if tag != `` {
			entries = append(entries, egressRuleEntry{num: ordinal, tag: tag})
		}
	}
	return entries, nil
}

func extractEgressTag(line string) string {
	idx := strings.Index(line, egressRulePrefix)
	if idx < 0 {
		return ``
	}
	tail := line[idx:]
	end := len(tail)
	for i, ch := range tail {
		if ch == ' ' || ch == '"' || ch == '\'' {
			end = i
			break
		}
	}
	return tail[:end]
}

func listFirewallChain(bin string) ([]string, error) {
	args := []string{`-w`, egressFirewallWait, `-S`, egressFirewallChain}
	out, err := runFirewallOutput(bin, args...)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSpace(out), "\n"), nil
}

func deleteFirewallRules(bin string, nums []int) error {
	if len(nums) == 0 {
		return nil
	}
	sort.Sort(sort.Reverse(sort.IntSlice(nums)))
	for _, num := range nums {
		args := []string{`-w`, egressFirewallWait, `-D`, egressFirewallChain, strconv.Itoa(num)}
		if err := runFirewall(bin, args...); err != nil {
			return err
		}
	}
	return nil
}

func runFirewall(bin string, args ...string) error {
	_, err := runFirewallOutput(bin, args...)
	return err
}

func runFirewallOutput(bin string, args ...string) (string, error) {
	var stderr bytes.Buffer
	// #nosec G204 -- bin 仅来自本文件固定常量 iptables/ip6tables，参数逐个传递，不经过 shell。
	cmd := exec.Command(bin, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == `` {
			msg = strings.TrimSpace(string(out))
		}
		return ``, fmt.Errorf(`%s %s 执行失败: %w %s`, bin, strings.Join(args, ` `), err, msg)
	}
	return string(out), nil
}

func firewallChainMissing(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, `no chain/target/match by that name`) ||
		strings.Contains(msg, `does not exist`) ||
		strings.Contains(msg, `chain 'docker-user'`)
}
