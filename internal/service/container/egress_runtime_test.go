package container

import (
	"strings"
	"testing"

	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"
)

// TestSetContainerEgressAllEngines 非 Docker 引擎在容器 netns 的 OUTPUT 链下发并清理规则。
func TestSetContainerEgressAllEngines(t *testing.T) {
	for _, engine := range []string{`kiri`, `podman`, `nerdctl`, `lxc`} {
		t.Run(engine, func(t *testing.T) {
			f := newFakeEngine(t)
			newEgressDB(t)
			logPath := installFakeFirewall(t, ``, ``)
			restore := SetContainerTargetsForTest([]RuntimeTarget{{
				Endpoint: `unix://` + f.sock, Kind: engine, Owner: `root`,
			}})
			defer restore()

			ref := `c-` + engine
			name := `egress-` + engine
			inspect := egressInspect(egressInspectSpec{
				id: ref, name: name, running: true, networkID: `n1`, ipv4: `10.0.0.2`,
			})
			mountEgressInspect(f, ref, inspect)

			s := &Service{}
			status, err := s.SetContainerEgress(ref, true)
			if err != nil {
				t.Fatalf(`%s 引擎开启出站隔离不应报错: %v`, engine, err)
			}
			if !status.Enabled || !status.Applied {
				t.Fatalf(`%s 引擎应 enabled=true applied=true，实际 %+v`, engine, status)
			}
			policy, err := containerrepo.NewEgressRepo().Find(engine, name)
			if err != nil || policy == nil {
				t.Fatalf(`%s 引擎策略应落库: policy=%+v err=%v`, engine, policy, err)
			}
			if strings.Compare(policy.RuleTag, egressRuleTag(engine, name)) != 0 {
				t.Fatalf(`%s 引擎规则备注异常: %+v`, engine, policy)
			}
			wantRule := `nsenter|-t 4242 -n -- iptables -w 5 -I OUTPUT 1 -s 10.0.0.2/32`
			if !logContainsPrefix(t, logPath, wantRule) {
				t.Fatalf(`%s 引擎应在 netns OUTPUT 链下发规则: %v`, engine, readFakeFirewallLog(t, logPath))
			}

			status, err = s.SetContainerEgress(ref, false)
			if err != nil {
				t.Fatalf(`%s 引擎关闭出站隔离不应报错: %v`, engine, err)
			}
			if status.Enabled || status.Applied {
				t.Fatalf(`%s 引擎关闭结果异常: %+v`, engine, status)
			}
			if policy, err := containerrepo.NewEgressRepo().Find(engine, name); err != nil || policy != nil {
				t.Fatalf(`%s 引擎关闭后策略应删除: policy=%+v err=%v`, engine, policy, err)
			}
			if !logContainsPrefix(t, logPath, `nsenter|-t 4242 -n -- iptables -w 5 -S OUTPUT`) {
				t.Fatalf(`%s 引擎关闭时应检查 netns OUTPUT 链: %v`, engine, readFakeFirewallLog(t, logPath))
			}
		})
	}
}

// TestSetContainerEgressDockerUsesHostChain Docker 必须继续使用宿主机 DOCKER-USER 链。
func TestSetContainerEgressDockerUsesHostChain(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	logPath := installFakeFirewall(t, ``, ``)
	inspect := egressInspect(egressInspectSpec{id: `c-docker`, name: `egress-docker`, running: true, networkID: `n1`, ipv4: `172.17.0.5`})
	mountEgressInspect(f, `c-docker`, inspect)
	mountEgressNetwork(f, `n1`, `bridge`)

	if _, err := (&Service{}).SetContainerEgress(`c-docker`, true); err != nil {
		t.Fatalf(`Docker 开启出站隔离不应报错: %v`, err)
	}
	lines := readFakeFirewallLog(t, logPath)
	if !logContainsPrefix(t, logPath, `iptables|-w 5 -I DOCKER-USER 1 -s 172.17.0.5/32`) {
		t.Fatalf(`Docker 应使用宿主机 DOCKER-USER 链: %v`, lines)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, `nsenter|`) {
			t.Fatalf(`Docker 不应进入 netns: %v`, lines)
		}
	}
}

// logContainsPrefix 判断假防火墙日志中是否存在指定前缀的调用。
func logContainsPrefix(t *testing.T, path, prefix string) bool {
	t.Helper()
	for _, line := range readFakeFirewallLog(t, path) {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
