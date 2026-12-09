// egress_iptables_list.go 容器出站隔离规则的查询与删除辅助。
package container

import (
	"sort"
	"strconv"
	"strings"
)

type egressRuleEntry struct {
	num int
	tag string
}

func egressRuleNumbers(pid int, bin, chain, tag string) ([]int, error) {
	lines, err := listFirewallChain(pid, bin, chain)
	if err != nil {
		return nil, err
	}
	var nums []int
	ordinal := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `-A `+chain+` `) {
			continue
		}
		ordinal++
		if strings.Contains(line, tag) {
			nums = append(nums, ordinal)
		}
	}
	return nums, nil
}

func listEgressRules(pid int, bin, chain string) ([]egressRuleEntry, error) {
	lines, err := listFirewallChain(pid, bin, chain)
	if err != nil {
		return nil, err
	}
	var entries []egressRuleEntry
	ordinal := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `-A `+chain+` `) {
			continue
		}
		ordinal++
		tag := extractEgressTag(line)
		if strings.Compare(tag, ``) != 0 {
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

func listFirewallChain(pid int, bin, chain string) ([]string, error) {
	args := []string{`-w`, egressFirewallWait, `-S`, chain}
	out, err := runFirewallOutput(pid, bin, args...)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSpace(out), "\n"), nil
}

func deleteFirewallRules(pid int, bin, chain string, nums []int) error {
	if len(nums) == 0 {
		return nil
	}
	sort.Sort(sort.Reverse(sort.IntSlice(nums)))
	for _, num := range nums {
		args := []string{`-w`, egressFirewallWait, `-D`, chain, strconv.Itoa(num)}
		if err := runFirewall(pid, bin, args...); err != nil {
			return err
		}
	}
	return nil
}
