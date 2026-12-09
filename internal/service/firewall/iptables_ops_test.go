package firewall

import (
	"errors"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// stubExec 替换命令执行器，记录下发的命令并按预设结果返回。
// 返回的 *[][]string 为实际下发的命令（每个元素是完整参数列表）。
func stubExec(t *testing.T, results map[string]gcsexec.Result) *[][]string {
	t.Helper()
	calls := &[][]string{}
	runExec = func(_ int, name string, args ...string) gcsexec.Result {
		line := strings.Join(append([]string{name}, args...), ` `)
		*calls = append(*calls, append([]string{name}, args...))
		if res, ok := results[line]; ok {
			return res
		}
		return gcsexec.Result{ExitCode: 0}
	}
	t.Cleanup(func() { runExec = gcsexec.Run })
	return calls
}

// execFailure 构造「命令启动成功但非零退出」的结果（这是之前被当成成功的场景）
func execFailure(output string) gcsexec.Result {
	return gcsexec.Result{Output: output, ExitCode: 1, Err: errors.New(`exit status 1`)}
}

// commandLines 把记录到的命令拼回可读文本，便于断言
func commandLines(calls *[][]string) []string {
	out := make([]string, 0, len(*calls))
	for _, c := range *calls {
		out = append(out, strings.Join(c, ` `))
	}
	return out
}

// TestIptablesDisableSetsPolicyAndFlushes 关闭防火墙必须同时改默认策略与清空规则：
// 只清规则时默认策略 DROP 仍会丢包，用户看到的就是「关闭未生效」。
func TestIptablesDisableSetsPolicyAndFlushes(t *testing.T) {
	calls := stubExec(t, nil)

	if err := newIptables(NewRunner()).Disable(); err != nil {
		t.Fatalf("关闭防火墙不应报错：%v", err)
	}
	want := []string{
		`iptables -P INPUT ACCEPT`,
		`iptables -P OUTPUT ACCEPT`,
		`iptables -P FORWARD ACCEPT`,
		`iptables -F INPUT`,
		`iptables -F OUTPUT`,
		`iptables -F FORWARD`,
	}
	got := commandLines(calls)
	if len(got) != len(want) {
		t.Fatalf("关闭命令数不符：得到 %v，期望 %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf("第 %d 条命令不符：得到 %q，期望 %q", i+1, got[i], want[i])
		}
	}
}

// TestIptablesDisableReportsCommandFailure 清空失败必须报错并带上命令原始输出。
//
// 回归点：此前用 Run 且不看退出码，iptables -F 失败时接口照样返回「操作成功」，
// 面板状态于是永远显示已启用。
func TestIptablesDisableReportsCommandFailure(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`iptables -F INPUT`: execFailure("iptables: Permission denied (you must be root)."),
	})

	err := newIptables(NewRunner()).Disable()
	if err == nil {
		t.Fatal("清空规则失败时必须返回错误，不能报操作成功")
	}
	if !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("错误信息应包含命令原始输出，实际 %q", err.Error())
	}
	if !strings.Contains(err.Error(), `INPUT`) {
		t.Fatalf("错误信息应指明失败的链，实际 %q", err.Error())
	}
}

// TestIptablesDisableStopsOnPolicyFailure 默认策略设置失败时立即中止，不再继续清规则
func TestIptablesDisableStopsOnPolicyFailure(t *testing.T) {
	calls := stubExec(t, map[string]gcsexec.Result{
		`iptables -P INPUT ACCEPT`: execFailure("iptables: Bad policy name."),
	})

	err := newIptables(NewRunner()).Disable()
	if err == nil {
		t.Fatal("设置默认策略失败时必须返回错误")
	}
	if !strings.Contains(err.Error(), `默认策略`) {
		t.Fatalf("错误信息应说明是默认策略失败，实际 %q", err.Error())
	}
	for _, line := range commandLines(calls) {
		if strings.HasPrefix(line, `iptables -F`) {
			t.Fatalf("默认策略失败后不应继续清空规则，实际下发了 %q", line)
		}
	}
}

// TestIptablesEnableReloadsSavedRules 开启 = 重新加载已保存规则（而不是保存当前空规则）
func TestIptablesEnableReloadsSavedRules(t *testing.T) {
	calls := stubExec(t, nil)

	if err := newIptables(NewRunner()).Enable(); err != nil {
		t.Fatalf("开启防火墙不应报错：%v", err)
	}
	got := commandLines(calls)
	if len(got) != 1 || strings.Compare(got[0], `netfilter-persistent reload`) != 0 {
		t.Fatalf("开启应只下发一次加载命令，实际 %v", got)
	}
}

// TestIptablesEnableWithoutSavedRules 没有任何持久化工具可用时给出明确错误，
// 而不是「保存当前空规则」把已保存的规则清掉。
func TestIptablesEnableWithoutSavedRules(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`netfilter-persistent reload`: execFailure("netfilter-persistent: command not found"),
		`service iptables restart`:    execFailure("iptables: unrecognized service"),
		`systemctl restart iptables`:  execFailure("Unit iptables.service not found."),
	})

	err := newIptables(NewRunner()).Enable()
	if !errors.Is(err, ErrNoSavedRules) {
		t.Fatalf("应返回 ErrNoSavedRules，实际 %v", err)
	}
}

// TestRunLoggedCarriesRawOutput RunLogged 失败时返回的错误必须就是命令原始输出，
// 保证「面板报错 → 日志里有原始回显」。
func TestRunLoggedCarriesRawOutput(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`systemctl disable --now firewalld`: execFailure("Failed to disable unit: Unit firewalld.service not loaded."),
	})

	_, err := NewRunner().RunLogged(`关闭 firewalld`, `systemctl`, `disable`, `--now`, `firewalld`)
	if err == nil {
		t.Fatal("非零退出必须返回错误")
	}
	if !strings.Contains(err.Error(), `Unit firewalld.service not loaded`) {
		t.Fatalf("错误信息应为命令原始输出，实际 %q", err.Error())
	}
}

// TestFirewalldDisableReportsFailure systemctl 类操作同样不能吞掉失败
func TestFirewalldDisableReportsFailure(t *testing.T) {
	stubExec(t, map[string]gcsexec.Result{
		`systemctl disable --now firewalld`: execFailure("Failed to disable unit: Access denied"),
	})

	if err := newFirewalld(NewRunner()).Disable(); err == nil {
		t.Fatal("firewalld 关闭失败时必须返回错误")
	}
}
