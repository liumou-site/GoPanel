// egress_iptables.go 容器出站隔离的防火墙操作。
//
// Docker 使用宿主机 DOCKER-USER 链（Docker 在 FORWARD 中保留给用户的链，
// 重启 Docker 不会清空自定义规则，宿主重启后仍由服务层对账）。
// Kiri / Podman / nerdctl / LXC 使用容器网络命名空间 OUTPUT 链：这些引擎的
// bridge 可能关闭 nf_call_iptables（Kiri 默认如此），宿主机 FORWARD 规则看不到
// 容器发出的包；进入 netns 操作则不受引擎网络实现影响。
//
// 两条路径都只匹配源地址=容器 IP 且 conntrack 状态为 NEW 的包，
// ESTABLISHED/RELATED 放行，因此外部访问映射端口的回包不受影响。
package container

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
)

const (
	egressFirewallChain = `DOCKER-USER`
	egressNetnsChain    = `OUTPUT`
	egressFirewallWait  = `5`
)

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ensureEgressPrerequisites 校验规则下发所需的命令。
// Docker 走宿主机链；其他引擎进入容器 netns，因此还需要 nsenter。
func ensureEgressPrerequisites(engine string, pid int, ips egressIPs) error {
	if len(ips.v4) > 0 && !commandExists(`iptables`) {
		return fmt.Errorf(`宿主机缺少 iptables，无法下发 IPv4 出站隔离规则`)
	}
	if len(ips.v6) > 0 && !commandExists(`ip6tables`) {
		return fmt.Errorf(`宿主机缺少 ip6tables，无法下发 IPv6 出站隔离规则`)
	}
	if strings.Compare(defaultEgressEngine(engine), egressEngineDocker) != 0 && pid > 0 && !commandExists(`nsenter`) {
		return fmt.Errorf(`宿主机缺少 nsenter，无法进入容器网络命名空间`)
	}
	return nil
}

// addEgressRules 按引擎选择规则位置：Docker 走 DOCKER-USER，其余走容器 netns OUTPUT。
func addEgressRules(engine string, pid int, tag string, ips egressIPs) error {
	if strings.Compare(defaultEgressEngine(engine), egressEngineDocker) == 0 {
		return addHostEgressRules(tag, ips)
	}
	if pid <= 0 {
		return fmt.Errorf(`容器网络命名空间进程不可用`)
	}
	return addNetnsEgressRules(pid, tag, ips)
}

func addHostEgressRules(tag string, ips egressIPs) error {
	if len(ips.v4) > 0 {
		p := containerdata.EgressRuleParams{PID: 0, Bin: `iptables`, Chain: egressFirewallChain, Tag: tag, IPs: ips.v4, Suffix: `/32`}
		if err := addEgressRulesFor(p); err != nil {
			return err
		}
	}
	if len(ips.v6) > 0 {
		p := containerdata.EgressRuleParams{PID: 0, Bin: `ip6tables`, Chain: egressFirewallChain, Tag: tag, IPs: ips.v6, Suffix: `/128`}
		if err := addEgressRulesFor(p); err != nil {
			return err
		}
	}
	return nil
}

func addNetnsEgressRules(pid int, tag string, ips egressIPs) error {
	if len(ips.v4) > 0 {
		p := containerdata.EgressRuleParams{PID: pid, Bin: `iptables`, Chain: egressNetnsChain, Tag: tag, IPs: ips.v4, Suffix: `/32`}
		if err := addEgressRulesFor(p); err != nil {
			return err
		}
	}
	if len(ips.v6) > 0 {
		p := containerdata.EgressRuleParams{PID: pid, Bin: `ip6tables`, Chain: egressNetnsChain, Tag: tag, IPs: ips.v6, Suffix: `/128`}
		if err := addEgressRulesFor(p); err != nil {
			return err
		}
	}
	return nil
}

func addEgressRulesFor(p containerdata.EgressRuleParams) error {
	for _, ip := range p.IPs {
		args := []string{
			`-w`, egressFirewallWait,
			`-I`, p.Chain, `1`,
			`-s`, ip + p.Suffix,
			`-m`, `conntrack`, `--ctstate`, `NEW`,
			`-m`, `comment`, `--comment`, p.Tag,
			`-j`, `DROP`,
		}
		if err := runFirewall(p.PID, p.Bin, args...); err != nil {
			return err
		}
	}
	return nil
}

// removeEgressRules 清理一组备注对应的规则；Docker 清宿主机链，其他引擎清 netns。
// 多个备注（新/旧/legacy）逐个尝试，最后合并错误。
func removeEgressRules(engine string, pid int, tags ...string) error {
	var errs []error
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if strings.Compare(tag, ``) == 0 {
			continue
		}
		if strings.Compare(defaultEgressEngine(engine), egressEngineDocker) == 0 {
			if err := removeHostEgressRules(tag); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if pid > 0 {
			if err := removeNetnsEgressRules(pid, tag); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func removeHostEgressRules(tag string) error {
	for _, bin := range []string{`iptables`, `ip6tables`} {
		if !commandExists(bin) {
			continue
		}
		nums, err := egressRuleNumbers(0, bin, egressFirewallChain, tag)
		if err != nil {
			if firewallChainMissing(err) {
				continue
			}
			return err
		}
		if err := deleteFirewallRules(0, bin, egressFirewallChain, nums); err != nil {
			return err
		}
	}
	return nil
}

func removeNetnsEgressRules(pid int, tag string) error {
	for _, bin := range []string{`iptables`, `ip6tables`} {
		if !commandExists(bin) {
			continue
		}
		nums, err := egressRuleNumbers(pid, bin, egressNetnsChain, tag)
		if err != nil {
			if firewallChainMissing(err) {
				continue
			}
			return err
		}
		if err := deleteFirewallRules(pid, bin, egressNetnsChain, nums); err != nil {
			return err
		}
	}
	return nil
}

// cleanupOrphanHostEgressRules 清理 Docker 宿主机链中数据库已无对应策略的规则。
func cleanupOrphanHostEgressRules(active map[string]struct{}) error {
	for _, bin := range []string{`iptables`, `ip6tables`} {
		if !commandExists(bin) {
			continue
		}
		entries, err := listEgressRules(0, bin, egressFirewallChain)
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
		if err := deleteFirewallRules(0, bin, egressFirewallChain, orphan); err != nil {
			return err
		}
	}
	return nil
}

func runFirewall(pid int, bin string, args ...string) error {
	_, err := runFirewallOutput(pid, bin, args...)
	return err
}

func runFirewallOutput(pid int, bin string, args ...string) (string, error) {
	command := bin
	commandArgs := append([]string(nil), args...)
	if pid > 0 {
		command = `nsenter`
		commandArgs = append([]string{`-t`, strconv.Itoa(pid), `-n`, `--`, bin}, commandArgs...)
	}
	var stderr bytes.Buffer
	// #nosec G204 -- bin 仅来自本文件固定常量 iptables/ip6tables；nsenter 只接数值 PID。
	cmd := exec.Command(command, commandArgs...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Compare(msg, ``) == 0 {
			msg = strings.TrimSpace(string(out))
		}
		return ``, fmt.Errorf(`%s %s 执行失败: %w %s`, command, strings.Join(commandArgs, ` `), err, msg)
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
