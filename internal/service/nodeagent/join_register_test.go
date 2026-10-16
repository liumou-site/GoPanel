package nodeagent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeRegisterMaster 模拟主节点的 /api/agent/register：记下收到的令牌与自报身份，
// 按 preset 回信封（默认 200 + uuid/name）。
type fakeRegisterMaster struct {
	mu     sync.Mutex
	token  string
	report map[string]any
	code   int
	hits   int
}

func (f *fakeRegisterMaster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits++
	f.mu.Unlock()
	body := make([]byte, 4096)
	n, _ := r.Body.Read(body)
	f.mu.Lock()
	f.token = r.Header.Get("X-Node-Token")
	_ = json.Unmarshal(body[:n], &f.report)
	code := f.code
	f.mu.Unlock()
	if code == 0 {
		code = http.StatusOK
	}
	w.Header().Set(`Content-Type`, `application/json`)
	if code != http.StatusOK {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"code":401,"message":"接入令牌无效"}`))
		return
	}
	_, _ = w.Write([]byte(`{"code":200,"data":{"uuid":"node-uuid-1","name":"node-1"}}`))
}

// TestRegisterToMasterRoundTrip 保存接入后向主节点自报身份：令牌走头、身份走体，
// 主节点返回的 uuid/name 被解析出来。
func TestRegisterToMasterRoundTrip(t *testing.T) {
	svc := newTestService(t)
	master := &fakeRegisterMaster{}
	srv := httptest.NewServer(master)
	t.Cleanup(srv.Close)

	if err := svc.SetJoin(srv.URL, `tok-abc`); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	result, err := svc.RegisterToMaster(srv.URL, `tok-abc`, `http://10.0.0.2:12395`)
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if result.Uuid != `node-uuid-1` || result.Name != `node-1` {
		t.Fatalf("注册结果解析错误: %+v", result)
	}
	master.mu.Lock()
	defer master.mu.Unlock()
	if master.token != `tok-abc` {
		t.Fatalf("令牌应走 X-Node-Token 头，实际 %q", master.token)
	}
	if master.report[`hostname`] == `` || master.report[`address`] != `http://10.0.0.2:12395` {
		t.Fatalf("自报身份不完整: %+v", master.report)
	}
}

// TestRegisterToMasterRejected 主节点拒绝（如令牌无效）时如实带出原因，
// 不静默成功——调用方（CLI / 表单）要能把「已保存但没注册上」讲清楚。
func TestRegisterToMasterRejected(t *testing.T) {
	svc := newTestService(t)
	master := &fakeRegisterMaster{code: http.StatusUnauthorized}
	srv := httptest.NewServer(master)
	t.Cleanup(srv.Close)

	if _, err := svc.RegisterToMaster(srv.URL, `tok-bad`, ``); err == nil || !strings.Contains(err.Error(), `接入令牌无效`) {
		t.Fatalf("拒绝注册应带出原因，实际 %v", err)
	}
}

// TestSelfAddressPrefersSiteURL 站点地址（域名 / 反代部署）优先：那种场景下
// 网卡 IP 拼出来的地址一律不通。
func TestSelfAddressPrefersSiteURL(t *testing.T) {
	t.Setenv(`GOPANEL_BASE_URL`, `https://panel.example.com/admin/`)
	svc := newTestService(t)
	if got := svc.SelfAddress(`http://10.0.0.1:12395`); got != `https://panel.example.com/admin` {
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

// TestRegisterToMasterRequiresArgs 地址或令牌缺失按入参不合法拒绝，不发请求。
func TestRegisterToMasterRequiresArgs(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.RegisterToMaster(``, `tok`, ``); err == nil {
		t.Fatal(`缺少主节点地址应报错`)
	}
	if _, err := svc.RegisterToMaster(`http://10.0.0.1:12395`, ``, ``); err == nil {
		t.Fatal(`缺少令牌应报错`)
	}
}
