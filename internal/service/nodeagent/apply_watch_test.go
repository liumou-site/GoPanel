package nodeagent

// apply_watch_test.go 审批结果后台轮询的语义：
// approved 自动领取 API Key（纳管闭环的最后一环）、rejected 收敛退出。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// fakeMaster 起一个假主节点：对申请结果查询按脚本响应（approved / rejected）。
func fakeMaster(t *testing.T, state string, apiKey string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, `/api/agent/apply/`) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set(`Content-Type`, `application/json`)
		_, _ = w.Write([]byte(`{"code":200,"data":{"status":"` + state + `","node_uuid":"node-1","api_key":"` + apiKey + `"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// seedPendingApply 预置一张待审批申请：主节点地址 + 申请 ID + 申请凭据落库。
func seedPendingApply(t *testing.T, svc *Service, masterURL, applyUuid string) {
	t.Helper()
	for key, value := range map[string]string{
		nodeagentdata.KVKeyMaster:      masterURL,
		nodeagentdata.KVKeyApplyUuid:   applyUuid,
		nodeagentdata.KVKeyApplyStatus: `pending`,
	} {
		if err := svc.kv.SetValue(nodeagentdata.KVType, key, value, `text`); err != nil {
			t.Fatalf("预置 %s 失败: %v", key, err)
		}
	}
	stored, err := secret.Encrypt(`apply-secret-1`, secret.ContextNodeAgentApply)
	if err != nil {
		t.Fatalf("加密申请凭据失败: %v", err)
	}
	if err := svc.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyApplySecret, stored, `text`); err != nil {
		t.Fatalf("预置申请凭据失败: %v", err)
	}
}

// shortPollInterval 缩短轮询间隔（轮询循环先睡再查，间隔即测试时延）。
func shortPollInterval(t *testing.T) {
	t.Helper()
	prev := applyPollInterval
	applyPollInterval = time.Millisecond
	t.Cleanup(func() { applyPollInterval = prev })
}

// TestApplyWatchLoopClaimsApproved approved：自动领取 API Key 并落库——
// 无人值守的子节点由此完成纳管闭环（探测 / 隧道全部依赖这枚 Key）。
func TestApplyWatchLoopClaimsApproved(t *testing.T) {
	shortPollInterval(t)
	svc := newTestService(t)
	seedPendingApply(t, svc, fakeMaster(t, `approved`, `gnk_node-1_r4nd0m`).URL, `apply-1`)

	svc.applyWatchLoop() // approved 即返回

	if !svc.Joined() {
		t.Fatal("领取 Key 后应判定为已接入")
	}
	if _, _, err := svc.currentAPIKey(); err != nil {
		t.Fatalf("API Key 应已落库: %v", err)
	}
}

// TestApplyWatchLoopStopsOnRejected rejected：收敛退出且不落任何凭据。
func TestApplyWatchLoopStopsOnRejected(t *testing.T) {
	shortPollInterval(t)
	svc := newTestService(t)
	seedPendingApply(t, svc, fakeMaster(t, `rejected`, ``).URL, `apply-1`)

	svc.applyWatchLoop() // rejected 即返回

	if svc.Joined() {
		t.Fatal("被拒绝的申请不应产生接入凭据")
	}
}
