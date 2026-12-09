package hostnode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"
)

// newTunnelPairFor 造一对隧道连接并把主节点侧登记进注册表。
//
// 与 nodetunnel 包内测试的区别：这里只关心「节点服务是否优先走隧道」，
// 因此子节点侧用回调直接回包，不启动真实的 agent 路由。
func newTunnelPairFor(t *testing.T, uuid string) (*nodetunnelsvc.Registry, *nodetunnelsvc.Conn) {
	t.Helper()
	ready := make(chan *nodetunnelsvc.Conn, 1)
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ready <- nodetunnelsvc.NewConn(uuid, ws)
	}))
	t.Cleanup(srv.Close)

	childWS, _, err := websocket.DefaultDialer.Dial(`ws`+strings.TrimPrefix(srv.URL, `http`), nil)
	if err != nil {
		t.Fatalf("子节点拨号失败: %v", err)
	}
	master := <-ready
	child := nodetunnelsvc.NewConn(uuid, childWS)
	reg := nodetunnelsvc.NewRegistry()
	reg.Advertise(uuid, master)
	go master.ReadLoop()
	go child.ReadLoop()
	t.Cleanup(func() {
		reg.Shutdown()
		child.Close()
	})
	return reg, child
}

// TestTunnelIdentify 隧道端点身份校验：
// 正确 Key 返回节点身份（UUID + 注册地址），一切失败统一 ErrUnauthorized。
func TestTunnelIdentify(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-tunnel-test-key`)
	svc, _ := newMetricTestService(t)
	uuid, apiKey := registerTestNode(t, svc, `http://10.0.0.2:12395`)

	// 正确 Key：返回节点身份（IP 白名单比对依据 = 注册地址）
	identity, err := svc.TunnelIdentify(apiKey)
	if err != nil {
		t.Fatalf("正确 Key 应通过: %v", err)
	}
	if strings.Compare(identity.Uuid, uuid) != 0 || strings.Compare(identity.Address, `http://10.0.0.2:12395`) != 0 {
		t.Fatalf("身份不符: %+v", identity)
	}

	// 同一 Key 换到别的缺省场景：失败必须与「未知节点」等价（防枚举）
	cases := []struct {
		name string
		key  string
	}{
		{`空串`, ``},
		{`非 Key 随机串`, `random-garbage-token`},
		{`错误随机段`, `gnk_` + uuid + `_deadbeefdeadbeef`},
		{`别的节点的 Key`, `gnk_00000000-0000-0000-0000-0000000000ff_0000000000000000000000000000000000000000000000000000000000000000`},
	}
	for _, tc := range cases {
		if _, err := svc.TunnelIdentify(tc.key); !errors.Is(err, berrors.ErrUnauthorized) {
			t.Errorf("%s 应返回 ErrUnauthorized，实际 %v", tc.name, err)
		}
	}
}

// TestTunnelIdentifyNotJoined 节点记录里没有 Key（手工损坏数据）同样拒绝。
func TestTunnelIdentifyNotJoined(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-tunnel-test-key`)
	svc, _ := newMetricTestService(t)
	uuid, apiKey := registerTestNode(t, svc, `http://10.0.0.2:12395`)

	// 删掉节点记录：Key 内嵌的 UUID 查无此人 → 拒绝
	if err := svc.Delete(uuid); err != nil {
		t.Fatalf("删除节点失败: %v", err)
	}
	if _, err := svc.TunnelIdentify(apiKey); !errors.Is(err, berrors.ErrUnauthorized) {
		t.Fatalf("节点删除后应拒绝，实际 %v", err)
	}
}

// TestCheckEntityPrefersTunnel 有隧道时必须走隧道，不回退直连：
// 节点登记地址被改成必然不可达（NAT / 防火墙背后的真实形态），
// 探测仍然 online 且版本号来自隧道回包——数据来源只能隧道给。
func TestCheckEntityPrefersTunnel(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-tunnel-test-key`)
	svc, _ := newMetricTestService(t)
	uuid, _ := registerTestNode(t, svc, `http://127.0.0.1:1`) // 直连必然失败
	reg, child := newTunnelPairFor(t, uuid)
	svc.SetTunnels(reg)
	child.SetRequestHandler(func(_ context.Context, req *nd.Req) *nd.Resp {
		if strings.Compare(req.Path, `/api/agent/status`) != 0 {
			return &nd.Resp{Id: req.Id, Code: http.StatusNotFound}
		}
		return &nd.Resp{
			Id:   req.Id,
			Code: http.StatusOK,
			Body: []byte(`{"code":200,"data":{"version":"v9.9.9","os":"linux","arch":"arm64"}}`),
		}
	})

	node, err := svc.loadEntity(uuid)
	if err != nil {
		t.Fatalf("取节点失败: %v", err)
	}
	status, reason, err := svc.checkEntity(node)
	if err != nil {
		t.Fatalf("探测不应报本机错误: %v", err)
	}
	if strings.Compare(status, hostnodedata.StatusOnline) != 0 || strings.Compare(reason, ``) != 0 {
		t.Fatalf("隧道在线时探测应为 online，实际 %s（%s）", status, reason)
	}
	updated, err := svc.loadEntity(uuid)
	if err != nil {
		t.Fatalf("回读节点失败: %v", err)
	}
	if strings.Compare(updated.Version, `v9.9.9`) != 0 || strings.Compare(updated.OS, `linux`) != 0 {
		t.Fatalf("版本/系统应来自隧道回包，实际 %s / %s", updated.Version, updated.OS)
	}

	// 隧道断开 → 立刻失去通道：直连地址不可达，结论必须回到 offline
	reg.Remove(uuid)
	status, reason, err = svc.checkEntity(updated)
	if err != nil {
		t.Fatalf("失去隧道后探测不应报本机错误: %v", err)
	}
	if strings.Compare(status, hostnodedata.StatusOffline) != 0 || !strings.Contains(reason, `节点不可达`) {
		t.Fatalf("无隧道且地址不可达应为 offline，实际 %s（%s）", status, reason)
	}
}

// TestCheckEntityFallsBackToDirect 没有隧道时保持历史行为：带节点 Key
// 直接拨号登记地址，探测与令牌头都不变。
func TestCheckEntityFallsBackToDirect(t *testing.T) {
	t.Setenv(secret.EnvKey, `gopanel-hostnode-tunnel-test-key`)
	svc, _ := newMetricTestService(t)

	wantKey := ``
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Compare(r.URL.Path, `/api/agent/status`) != 0 {
			http.NotFound(w, r)
			return
		}
		if strings.Compare(r.Header.Get(`X-Node-API-Key`), wantKey) != 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"version":"v1.0.1","os":"linux","arch":"amd64"}}`))
	}))
	t.Cleanup(srv.Close)

	uuid, apiKey := registerTestNode(t, svc, srv.URL)
	wantKey = apiKey

	node, err := svc.loadEntity(uuid)
	if err != nil {
		t.Fatalf("取节点失败: %v", err)
	}
	status, reason, err := svc.checkEntity(node)
	if err != nil {
		t.Fatalf("探测失败: %v", err)
	}
	if strings.Compare(status, hostnodedata.StatusOnline) != 0 || strings.Compare(reason, ``) != 0 {
		t.Fatalf("直连可达时应为 online，实际 %s（%s）", status, reason)
	}
	updated, err := svc.loadEntity(uuid)
	if err != nil {
		t.Fatalf("回读节点失败: %v", err)
	}
	if strings.Compare(updated.Version, `v1.0.1`) != 0 {
		t.Fatalf("版本应来自直连回包，实际 %s", updated.Version)
	}
}
