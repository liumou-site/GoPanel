package nodeagent

import (
	"strings"
	"testing"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
)

// testMaster 合法主节点地址。
const testMaster = `http://10.0.0.1:12395`

// newTestAPIKey 构造与指定节点 UUID 绑定的合法 Key。
func newTestAPIKey(nodeUuid, random string) string {
	return hostnodedata.APIKeyPrefix + nodeUuid + `_` + random
}

// TestAPIKeyLifecycle 专属 API Key 生命周期与绑定边界：
// 未接入一律拒绝 → 落库后可校验 → 换节点 UUID 的 Key 必失败 →
// 解除接入后立即失效。
//
// 这条链就是 /api/agent/* 的 401 边界：Key 与节点 ID 的绑定关系一旦松动，
// 一枚 Key 就能拿去接管另一台节点。
func TestAPIKeyLifecycle(t *testing.T) {
	svc := newTestService(t)
	const nodeUuid = `node-uuid-1`
	apiKey := newTestAPIKey(nodeUuid, `abcdef0123456789`)

	if got := svc.VerifyReason(apiKey); got != nodeagentdata.VerifyNotJoined {
		t.Fatalf("未接入时应判定为未接入，实际 %v", got)
	}
	if view, err := svc.Self(); err != nil || view.Configured {
		t.Fatalf("未接入时 configured 应为 false，实际 %+v (err=%v)", view, err)
	}

	if err := svc.saveAPIKey(nodeUuid, apiKey); err != nil {
		t.Fatalf("保存 API Key 失败: %v", err)
	}
	if got := svc.VerifyReason(apiKey); got != nodeagentdata.VerifyOK {
		t.Fatalf("接入后应通过校验，实际 %v", got)
	}
	// 绑定校验：同一枚随机串换个节点 UUID 就不该通过
	if svc.VerifyReason(newTestAPIKey(`node-uuid-2`, `abcdef0123456789`)) == nodeagentdata.VerifyOK {
		t.Fatal("别的节点的 Key 不应通过校验")
	}
	// 同 UUID 不同随机串：绑定对但密钥本体不对
	if svc.VerifyReason(newTestAPIKey(nodeUuid, `ffffffffffffffff`)) == nodeagentdata.VerifyOK {
		t.Fatal("错误随机串不应通过校验")
	}
	if svc.VerifyReason(``) == nodeagentdata.VerifyOK {
		t.Fatal("空 Key 不应通过校验")
	}

	// 落库前同样守住绑定关系：UUID 不符直接拒收
	if err := svc.saveAPIKey(nodeUuid, newTestAPIKey(`node-uuid-9`, `abcdef`)); err == nil {
		t.Fatal("节点 UUID 与 Key 不匹配时应拒绝落库")
	}
	if err := svc.saveAPIKey(nodeUuid, ``); err == nil {
		t.Fatal("空 Key 应被拒绝")
	}

	if view, err := svc.Self(); err != nil || !view.Configured || strings.Compare(view.NodeUuid, nodeUuid) != 0 {
		t.Fatalf("接入后应展示节点 UUID，实际 %+v (err=%v)", view, err)
	}

	if err := svc.Leave(); err != nil {
		t.Fatalf("解除接入失败: %v", err)
	}
	if svc.VerifyReason(apiKey) == nodeagentdata.VerifyOK {
		t.Fatal("解除接入后应拒绝原 Key（缓存须立即失效）")
	}
	if view, err := svc.Self(); err != nil || view.Configured {
		t.Fatalf("解除接入后 configured 应为 false，实际 %+v (err=%v)", view, err)
	}
}
