package hostnode

import (
	"errors"
	"strings"
	"testing"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
)

// registerTestNode 走完整新链路：主节点签发注册命令 → 节点持令牌自报身份注册。
// 返回节点 UUID 与令牌明文（供测试模拟节点端 / 重置后对比）。
func registerTestNode(t *testing.T, svc *Service, address string) (uuid, token string) {
	t.Helper()
	issued, err := svc.IssueCommand(``)
	if err != nil {
		t.Fatalf("签发注册命令失败: %v", err)
	}
	result, err := svc.Register(issued.Token, &hostnodedata.RegisterInput{
		Hostname: `node-1`, Address: address, Version: `v9.9.9`, OS: `linux`, Arch: `amd64`,
	})
	if err != nil {
		t.Fatalf("节点注册失败: %v", err)
	}
	return result.Uuid, issued.Token
}

// TestIssueCommandCreatesNoNode 签发注册命令只落注册令牌，不产生任何节点记录。
//
// 这是「主节点不能添加节点」的底线：命令没被执行之前，主节点侧看不到节点。
func TestIssueCommandCreatesNoNode(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, repo := newMetricTestService(t)

	issued, err := svc.IssueCommand(`留给北京机器`)
	if err != nil {
		t.Fatalf("签发注册命令失败: %v", err)
	}
	if issued.Token == `` {
		t.Fatal("签发结果应含令牌明文")
	}
	nodes, total, err := repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil || total != 0 || len(nodes) != 0 {
		t.Fatalf("签发不应创建节点，实际 total=%d err=%v", total, err)
	}
	joins, err := repo.ListJoins()
	if err != nil || len(joins) != 1 {
		t.Fatalf("应有一枚未消费的注册令牌，实际 %d 枚 err=%v", len(joins), err)
	}
	if joins[0].UsedAt != 0 || joins[0].NodeUuid != `` {
		t.Fatalf("注册令牌应未被消费: %+v", joins[0])
	}
}

// TestRegisterCreatesNodeAndIsIdempotent 首次注册创建节点；同一枚命令重复执行
// 不重复建号（刷新既有节点）。
func TestRegisterCreatesNodeAndIsIdempotent(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, repo := newMetricTestService(t)

	uuid, token := registerTestNode(t, svc, `http://10.0.0.2:12395`)

	node, err := repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
	if err != nil {
		t.Fatalf("读节点失败: %v", err)
	}
	if node.Name != `node-1` || node.Address != `http://10.0.0.2:12395` || node.Status != hostnodedata.StatusUnknown {
		t.Fatalf("注册落库内容错误: %+v", node)
	}

	again, err := svc.Register(token, &hostnodedata.RegisterInput{Hostname: `node-1`, Address: `http://10.0.0.2:12395`})
	if err != nil {
		t.Fatalf("重复注册应成功: %v", err)
	}
	if again.Uuid != uuid {
		t.Fatalf("重复注册应刷新同一节点，实际 %s != %s", again.Uuid, uuid)
	}
	_, total, err := repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil || total != 1 {
		t.Fatalf("重复注册不应新增节点，实际 total=%d err=%v", total, err)
	}
}

// TestRegisterNameConflictSuffix 两台不同机器自报同一主机名：自动追加序号，
// 不冲突、不覆盖。
func TestRegisterNameConflictSuffix(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, repo := newMetricTestService(t)

	registerTestNode(t, svc, `http://10.0.0.2:12395`)

	second, err := svc.IssueCommand(``)
	if err != nil {
		t.Fatalf("签发第二枚注册命令失败: %v", err)
	}
	result, err := svc.Register(second.Token, &hostnodedata.RegisterInput{
		Hostname: `node-1`, Address: `http://10.0.0.3:12395`,
	})
	if err != nil {
		t.Fatalf("第二台注册失败: %v", err)
	}
	if result.Name != `node-1-2` {
		t.Fatalf("重名应加序号，实际 %q", result.Name)
	}
	_, total, err := repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil || total != 2 {
		t.Fatalf("应有两台节点，实际 total=%d err=%v", total, err)
	}
}

// TestRegisterRejectsUnknownToken 任意非签发令牌一律拒绝：主节点无法被凭空添加。
func TestRegisterRejectsUnknownToken(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, _ := newMetricTestService(t)

	if _, err := svc.Register(strings.Repeat(`f`, 64), &hostnodedata.RegisterInput{Hostname: `x`}); !errors.Is(err, berrors.ErrUnauthorized) {
		t.Fatalf("未知令牌应拒绝，实际 %v", err)
	}
	if _, err := svc.Register(``, &hostnodedata.RegisterInput{Hostname: `x`}); !errors.Is(err, berrors.ErrInvalidInput) {
		t.Fatalf("空令牌应按入参不合法拒绝，实际 %v", err)
	}
}

// TestRegisterAfterResetToken 重置令牌后：旧命令彻底失效（ErrUnauthorized），
// 新命令可重新注册并刷新同一节点（不新建）。
func TestRegisterAfterResetToken(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, _ := newMetricTestService(t)

	uuid, oldToken := registerTestNode(t, svc, `http://10.0.0.2:12395`)
	newToken, err := svc.ResetToken(uuid)
	if err != nil {
		t.Fatalf("重置令牌失败: %v", err)
	}
	if _, err := svc.Register(oldToken, &hostnodedata.RegisterInput{Hostname: `node-1`}); !errors.Is(err, berrors.ErrUnauthorized) {
		t.Fatalf("旧命令应彻底失效，实际 %v", err)
	}
	result, err := svc.Register(newToken, &hostnodedata.RegisterInput{
		Hostname: `node-1`, Address: `http://10.0.0.2:12395`,
	})
	if err != nil {
		t.Fatalf("新令牌应能重新注册: %v", err)
	}
	if result.Uuid != uuid {
		t.Fatalf("重注册应刷新同一节点，实际 %s != %s", result.Uuid, uuid)
	}
}

// TestDeleteNodeRevokesJoin 删除节点同步作废其注册令牌。
func TestDeleteNodeRevokesJoin(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-join-test-key`)
	svc, repo := newMetricTestService(t)

	uuid, token := registerTestNode(t, svc, `http://10.0.0.2:12395`)
	if err := svc.Delete(uuid); err != nil {
		t.Fatalf("删除节点失败: %v", err)
	}
	if _, err := svc.Register(token, &hostnodedata.RegisterInput{Hostname: `node-1`}); !errors.Is(err, berrors.ErrUnauthorized) {
		t.Fatalf("删除后旧命令应失效，实际 %v", err)
	}
	joins, err := repo.ListJoins()
	if err != nil {
		t.Fatalf("读注册令牌失败: %v", err)
	}
	for _, join := range joins {
		if join.NodeUuid == uuid {
			t.Fatalf("已删除节点的注册令牌应被作废: %+v", join)
		}
	}
}
