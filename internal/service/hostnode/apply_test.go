package hostnode

import (
	"errors"
	"strings"
	"testing"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// testApplySecret 申请凭据（长度需大于 applySecretMinLen）。
const testApplySecret = `0123456789abcdef0123456789abcdef`

// registerTestNode 直接落库一个已绑定 API Key 的节点，供探测 / 升级等测试复用。
func registerTestNode(t *testing.T, svc *Service, address string) (uuid, apiKey string) {
	t.Helper()
	node := &hostnodedata.HostNode{Name: `test-node`, Address: address}
	node.ApplyDefaults()
	if err := svc.repo.Create(node); err != nil {
		t.Fatalf("建节点失败: %v", err)
	}
	apiKey = newAPIKey(node.Uuid)
	cipher, err := EncryptAPIKey(apiKey)
	if err != nil || strings.Compare(cipher, ``) == 0 {
		t.Fatalf("加密 API Key 失败: %v", err)
	}
	node.ApiKey = cipher
	if err := svc.repo.Update(node); err != nil {
		t.Fatalf("回写 API Key 失败: %v", err)
	}
	return node.Uuid, apiKey
}

// TestApplyApproveAndDeliver 接入申请全流程：
// 申请幂等 → 未审批不给 Key → 审批建节点并生成绑定 UUID 的 Key →
// 申请方凭 secret 领取 → 删除节点后申请与 Key 一并失效。
func TestApplyApproveAndDeliver(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-apply-test-key`)
	svc, _ := newMetricTestService(t)

	in := &hostnodedata.ApplyInput{
		RequestId: `req-1`,
		Secret:    testApplySecret,
		Hostname:  `node-a`,
		Address:   `http://127.0.0.1:1`, // 本地未监听端口，审批后的异步补探测立即失败退出，避免测试尾部残留拨号协程
		Version:   `1.0.0`,
	}
	applied, err := svc.Apply(in)
	if err != nil {
		t.Fatalf("受理申请失败: %v", err)
	}
	if strings.Compare(applied.Status, hostnodedata.ApplyPending) != 0 || strings.Compare(applied.Uuid, ``) == 0 {
		t.Fatalf("申请应处于待审批并带申请 ID: %+v", applied)
	}
	// 幂等：重复提交返回同一张申请
	again, err := svc.Apply(in)
	if err != nil || strings.Compare(again.Uuid, applied.Uuid) != 0 {
		t.Fatalf("重复提交应复用同一张申请: %+v (err=%v)", again, err)
	}

	// 申请凭据不对：不允许查询（也避免枚举申请 ID）
	if _, err := svc.ApplyState(applied.Uuid, `wrong-secret-value`); !errors.Is(err, berrors.ErrUnauthorized) {
		t.Fatalf("错误凭据应 401，实际 %v", err)
	}
	// 未审批：只有状态，没有 Key
	state, err := svc.ApplyState(applied.Uuid, testApplySecret)
	if err != nil || strings.Compare(state.Status, hostnodedata.ApplyPending) != 0 || strings.Compare(state.ApiKey, ``) != 0 {
		t.Fatalf("未审批不应下发 Key: %+v (err=%v)", state, err)
	}

	result, err := svc.Approve(applied.Uuid)
	if err != nil {
		t.Fatalf("审批失败: %v", err)
	}
	node, err := svc.loadEntity(result.Uuid)
	if err != nil {
		t.Fatalf("审批后应存在节点: %v", err)
	}
	if strings.Compare(node.ApiKey, ``) == 0 {
		t.Fatal("审批应生成 API Key 密文")
	}

	state, err = svc.ApplyState(applied.Uuid, testApplySecret)
	if err != nil {
		t.Fatalf("领取失败: %v", err)
	}
	if strings.Compare(state.Status, hostnodedata.ApplyApproved) != 0 || strings.Compare(state.ApiKey, ``) == 0 || strings.Compare(state.NodeUuid, result.Uuid) != 0 {
		t.Fatalf("审批后应下发绑定节点 UUID 的 Key: %+v", state)
	}
	if got := hostnodedata.ParseAPIKeyNode(state.ApiKey); strings.Compare(got, result.Uuid) != 0 {
		t.Fatalf("Key 内嵌节点 UUID 应为 %q，实际 %q", result.Uuid, got)
	}
	if plain, decErr := DecryptAPIKey(node.ApiKey); decErr != nil || strings.Compare(plain, state.ApiKey) != 0 {
		t.Fatalf("下发明文应与库中密文一致 (err=%v)", decErr)
	}

	// 删除节点：申请记录一并清理（Key 不可复用的落点）
	if err := svc.Delete(result.Uuid); err != nil {
		t.Fatalf("删除节点失败: %v", err)
	}
	if _, err := svc.ApplyState(applied.Uuid, testApplySecret); !errors.Is(err, berrors.ErrNotFound) {
		t.Fatalf("删除节点后申请应不可查，实际 %v", err)
	}
}

// TestChildNodeRejectsJoin 两级上限：本机已接入上级面板时，
// 既不再受理新的加入申请，也不能把存量申请批成三级链。
func TestChildNodeRejectsJoin(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-child-guard-key`)
	svc, _ := newMetricTestService(t)

	// 先在未接入状态下留一张存量申请（模拟接入上级之前已提交的申请）
	applied, err := svc.Apply(&hostnodedata.ApplyInput{
		RequestId: `req-child-1`,
		Secret:    testApplySecret,
		Hostname:  `node-child`,
	})
	if err != nil {
		t.Fatalf("受理申请失败: %v", err)
	}

	SetChildNodeChecker(func() bool { return true })
	t.Cleanup(func() { SetChildNodeChecker(nil) })

	_, err = svc.Apply(&hostnodedata.ApplyInput{
		RequestId: `req-grandchild`,
		Secret:    testApplySecret,
		Hostname:  `node-grandchild`,
	})
	if !errors.Is(err, ErrChildNode) {
		t.Fatalf("本机是子节点时应拒绝受理新申请，实际 %v", err)
	}
	if _, err := svc.Approve(applied.Uuid); !errors.Is(err, ErrChildNode) {
		t.Fatalf("本机是子节点时应拒绝审批存量申请，实际 %v", err)
	}
	state, err := svc.ApplyState(applied.Uuid, testApplySecret)
	if err != nil || strings.Compare(state.Status, hostnodedata.ApplyPending) != 0 {
		t.Fatalf("审批被拒后申请应保持待审批: %+v (err=%v)", state, err)
	}

	// 解除接入（判定恢复为 false）后主节点功能恢复
	SetChildNodeChecker(nil)
	if _, err := svc.Approve(applied.Uuid); err != nil {
		t.Fatalf("解除接入后应可正常审批: %v", err)
	}
}

// TestApplyReject 拒绝后申请方能看到原因，且不能再被批准。
func TestApplyReject(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-apply-reject-key`)
	svc, _ := newMetricTestService(t)

	applied, err := svc.Apply(&hostnodedata.ApplyInput{
		RequestId: `req-2`,
		Secret:    testApplySecret,
		Hostname:  `node-b`,
	})
	if err != nil {
		t.Fatalf("受理申请失败: %v", err)
	}
	if err := svc.Reject(applied.Uuid, `信息不完整`); err != nil {
		t.Fatalf("拒绝失败: %v", err)
	}
	state, err := svc.ApplyState(applied.Uuid, testApplySecret)
	if err != nil || strings.Compare(state.Status, hostnodedata.ApplyRejected) != 0 || strings.Compare(state.Remark, `信息不完整`) != 0 {
		t.Fatalf("应回传拒绝状态与原因: %+v (err=%v)", state, err)
	}
	if _, err := svc.Approve(applied.Uuid); err == nil {
		t.Fatal("已拒绝的申请不应能再批准")
	}
}
