package bastion

import (
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	cmdrepo "cnb.cool/liumou178/GoPanel/internal/repository/bastioncommand"
)

// drainAudit 等审计队列排空：生产路径从不阻塞等审计，测试需要它才能断言落库。
//
// 放在测试文件里而不是生产代码里，是因为它只服务断言 —— golangci 的 unused
// 不把「只有测试引用」当使用，留在 command_guard.go 会被判未使用。
func drainAudit() {
	// 等审计队列「真正落库」（含已出队未写完的在途记录），避免协程与测试
	// 库 / 临时目录生命周期交叉。
	auditInFlight.Wait()
}

// newGuardedLive 建立一个带守卫的在线会话（规则表由调用方先写好）。
func newGuardedLive(t *testing.T) *LiveSession {
	t.Helper()
	newBastionTestDB(t)
	invalidateMatcher()
	t.Cleanup(invalidateMatcher)
	svc := NewSessionService()
	live := openTestSession(t, svc)
	t.Cleanup(func() { _ = svc.Finish(live.SessionID, bastiondata.CloseBySelf, ``) })
	return live
}

// seedRule 插入一条启用的规则并清空编译缓存。
func seedRule(t *testing.T, cmd string) {
	t.Helper()
	repo := cmdrepo.New()
	rule := &bastiondata.CommandRule{Cmd: cmd, Match: bastiondata.MatchContains, Action: `block`, Enable: true}
	if err := repo.CreateRule(rule); err != nil {
		t.Fatalf("写入规则失败: %v", err)
	}
	invalidateMatcher()
}

func TestCommandGuardRejectsForbidden(t *testing.T) {
	live := newGuardedLive(t)
	seedRule(t, "rm -rf")
	g := NewCommandGuard(live)

	if rejected := g.Reject([]byte("rm -rf /tmp/x\r")); strings.Compare(rejected, "") == 0 {
		t.Fatal("命中规则应被拦截")
	}
	drainAudit()
}

func TestCommandGuardAllowsNormal(t *testing.T) {
	live := newGuardedLive(t)
	seedRule(t, "rm -rf")
	g := NewCommandGuard(live)

	if rejected := g.Reject([]byte("ls -l\r")); strings.Compare(rejected, "") != 0 {
		t.Fatalf("普通命令不应被拦截: %q", rejected)
	}
}

func TestCommandGuardRejectsSubstringVariant(t *testing.T) {
	live := newGuardedLive(t)
	seedRule(t, "rm -rf")
	g := NewCommandGuard(live)

	if rejected := g.Reject([]byte("sudo rm -rf /tmp/x\r")); strings.Compare(rejected, "") == 0 {
		t.Fatal("子串命中同样应拦截（sudo rm -rf）")
	}
}

func TestCommandGuardSkipsFullScreen(t *testing.T) {
	live := newGuardedLive(t)
	seedRule(t, "rm -rf")
	g := NewCommandGuard(live)

	// 模拟进入 vim（备用屏幕）：此后按键不当作命令
	live.WriteOutput([]byte("\x1b[?1049h"))
	if rejected := g.Reject([]byte("rm -rf /tmp/x\r")); strings.Compare(rejected, "") != 0 {
		t.Fatalf("全屏程序内不应拦截: %q", rejected)
	}
	// 退出全屏后恢复拦截
	live.WriteOutput([]byte("\x1b[?1049l"))
	if rejected := g.Reject([]byte("rm -rf /tmp/x\r")); strings.Compare(rejected, "") == 0 {
		t.Fatal("退出全屏后应恢复拦截")
	}
	drainAudit()
}

func TestCommandGuardRecordsEntered(t *testing.T) {
	live := newGuardedLive(t)
	g := NewCommandGuard(live)
	if rejected := g.Reject([]byte("uptime\r")); strings.Compare(rejected, "") != 0 {
		t.Fatalf("普通命令不应拦截: %q", rejected)
	}
	drainAudit() // 等审计队列排空，避免协程与测试库生命周期交叉
	// 审计异步落库，这里只验证记录模型构造正确
	m := g.hitModel(auditEntry{line: "uptime", kind: auditEntered})
	if m == nil || m.Blocked || strings.Compare(m.Command, "uptime") != 0 || strings.Compare(m.SessionId, live.SessionID) != 0 {
		t.Fatalf("审计记录构造不正确: %#v", m)
	}
}

func TestCommandGuardHitModelTruncates(t *testing.T) {
	live := newGuardedLive(t)
	g := NewCommandGuard(live)
	long := make([]byte, cmdAuditColumn*2)
	for i := range long {
		long[i] = 'a'
	}
	m := g.hitModel(auditEntry{line: string(long), kind: auditEntered})
	if m == nil || len([]rune(m.Command)) != cmdAuditColumn {
		t.Fatalf("超长命令应按字符截断到 %d", cmdAuditColumn)
	}
}

func TestCommandGuardNilSafe(t *testing.T) {
	var g *CommandGuard
	if rejected := g.Reject([]byte("rm -rf /\r")); strings.Compare(rejected, "") != 0 {
		t.Fatalf("nil 守卫应放行: %q", rejected)
	}
	if m := g.hitModel(auditEntry{line: "x"}); m != nil {
		t.Fatal("nil 守卫不应产出审计记录")
	}
}
