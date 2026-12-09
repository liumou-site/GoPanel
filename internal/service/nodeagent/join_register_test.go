package nodeagent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
)

// fakeApplyMaster 模拟主节点的接入申请链路：
//
//	POST /api/agent/apply        受理申请（记下自报信息，回 pending）
//	GET  /api/agent/apply/<id>   审批结果（回 approved + 专属 API Key）
type fakeApplyMaster struct {
	mu        sync.Mutex
	report    map[string]any
	applyCode int
	nodeUuid  string
	apiKey    string
}

func (f *fakeApplyMaster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(`Content-Type`, `application/json`)
	switch {
	case strings.HasSuffix(r.URL.Path, `/apply`):
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		f.mu.Lock()
		_ = json.Unmarshal(body, &f.report)
		code := f.applyCode
		f.mu.Unlock()
		if code != 0 && code != http.StatusOK {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"code":401,"message":"申请被拒绝"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"uuid":"apply-1","status":"pending"}}`))
	case strings.Contains(r.URL.Path, `/apply/`):
		if strings.Compare(r.Header.Get(nodeagentdata.HeaderApplySecret), ``) == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"message":"申请凭据无效"}`))
			return
		}
		f.mu.Lock()
		nodeUuid, apiKey := f.nodeUuid, f.apiKey
		f.mu.Unlock()
		payload := fmt.Sprintf(
			`{"code":200,"data":{"uuid":"apply-1","status":"approved","node_uuid":%q,"name":"node-1","api_key":%q}}`,
			nodeUuid, apiKey)
		_, _ = w.Write([]byte(payload))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// TestApplyRoundTrip 申请 → 审批 → 领取 API Key 的完整链路：
// 自报身份走请求体、申请凭据走请求头，领到的 Key 与节点 UUID 绑定。
func TestApplyRoundTrip(t *testing.T) {
	svc := newTestService(t)
	const nodeUuid = `node-uuid-1`
	apiKey := newTestAPIKey(nodeUuid, `abcdef0123456789`)
	master := &fakeApplyMaster{nodeUuid: nodeUuid, apiKey: apiKey}
	srv := httptest.NewServer(master)
	t.Cleanup(srv.Close)

	if _, err := svc.SetJoin(srv.URL); err != nil {
		t.Fatalf("保存主节点地址失败: %v", err)
	}
	joined, err := svc.RequestJoin(srv.URL, `http://10.0.0.2:12395`)
	if err != nil {
		t.Fatalf("提交申请失败: %v", err)
	}
	if !joined.Applied || strings.Compare(joined.ApplyUuid, `apply-1`) != 0 || strings.Compare(joined.Status, `pending`) != 0 {
		t.Fatalf("申请结果不正确: %+v", joined)
	}

	master.mu.Lock()
	report := master.report
	master.mu.Unlock()
	if report[`request_id`] == nil || report[`secret`] == nil {
		t.Fatalf("申请应携带本机生成的标识与凭据: %+v", report)
	}
	if report[`hostname`] == nil || report[`address`] != `http://10.0.0.2:12395` {
		t.Fatalf("申请自报身份不完整: %+v", report)
	}

	state, err := svc.RefreshApply()
	if err != nil {
		t.Fatalf("轮询审批结果失败: %v", err)
	}
	if strings.Compare(state.Status, `approved`) != 0 || strings.Compare(state.NodeUuid, nodeUuid) != 0 {
		t.Fatalf("应拿到已通过状态: %+v", state)
	}
	if got := svc.VerifyReason(apiKey); got != nodeagentdata.VerifyOK {
		t.Fatalf("领取到的 Key 应能通过本机校验，实际 %v", got)
	}
	view, err := svc.Self()
	if err != nil || !view.Configured || strings.Compare(view.NodeUuid, nodeUuid) != 0 {
		t.Fatalf("接入状态应显示已配置与节点 UUID: %+v (err=%v)", view, err)
	}
}

// TestApplyRejectedByMaster 主节点拒绝时如实带出原因，不静默成功。
func TestApplyRejectedByMaster(t *testing.T) {
	svc := newTestService(t)
	master := &fakeApplyMaster{applyCode: http.StatusUnauthorized}
	srv := httptest.NewServer(master)
	t.Cleanup(srv.Close)

	if _, err := svc.RequestJoin(srv.URL, ``); err == nil || !strings.Contains(err.Error(), `申请被拒绝`) {
		t.Fatalf("拒绝申请应带出原因，实际 %v", err)
	}
}

// TestRequestJoinRequiresMaster 主节点地址缺失按入参不合法拒绝，不发请求。
func TestRequestJoinRequiresMaster(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.RequestJoin(``, ``); err == nil {
		t.Fatal(`缺少主节点地址应报错`)
	}
}

// TestSelfAddressPrefersSiteURL 站点地址（域名 / 反代部署）优先：那种场景下
// 网卡 IP 拼出来的地址一律不通。
func TestSelfAddressPrefersSiteURL(t *testing.T) {
	t.Setenv(`GOPANEL_BASE_URL`, `https://panel.example.com/admin/`)
	svc := newTestService(t)
	if got := svc.SelfAddress(`http://10.0.0.1:12395`); strings.Compare(got, `https://panel.example.com/admin`) != 0 {
		t.Fatalf("应优先取站点地址，实际 %q", got)
	}
}

// TestSelfAddressFallsBackToOutboundIP 未配站点地址时：取到主节点的出口 IP + 面板端口。
func TestSelfAddressFallsBackToOutboundIP(t *testing.T) {
	svc := newTestService(t)
	// 127.0.0.1 是回环，outboundIP 会拒绝并回退网卡地址；只要拿到
	// 「http://<ip>:<port>」形态且端口合法即算推断成功
	got := svc.SelfAddress(`http://127.0.0.1:12395`)
	if !strings.HasPrefix(got, `http://`) || !strings.Contains(got, `:12395`) {
		t.Fatalf("应推断出带端口的面板地址，实际 %q", got)
	}
}
