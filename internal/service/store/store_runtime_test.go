package service

import (
	"strings"
	"testing"
)

func TestParseStoreComposePs(t *testing.T) {
	// 真实 compose v2 输出样例：两个服务（nginx 发布 18080，redis 未发布端口），
	// 发布端口会按 IPv4/IPv6 各出一条 Publisher，需要按端口号去重
	running := `{"Service":"web","State":"running","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":18080,"Protocol":"tcp"},{"URL":"::","TargetPort":80,"PublishedPort":18080,"Protocol":"tcp"}]}
{"Service":"db","State":"running","Publishers":null}
`
	state, ports := parseStoreComposePs(running)
	if strings.Compare(state, `running`) != 0 {
		t.Fatalf("运行中应判定为 running: %s", state)
	}
	if len(ports) != 1 || ports[0].Published != 18080 || ports[0].Target != 80 {
		t.Fatalf("端口应去重为 [{18080 80}]: %v", ports)
	}

	// 全部停止（exited）：仍能读到端口配置
	exited := `{"Service":"web","State":"exited","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":18080}]}
{"Service":"db","State":"exited","Publishers":null}
`
	state, ports = parseStoreComposePs(exited)
	if strings.Compare(state, `stopped`) != 0 {
		t.Fatalf("全部退出应判定为 stopped: %s", state)
	}
	if len(ports) != 1 || ports[0].Published != 18080 {
		t.Fatalf("停止状态端口应保留: %v", ports)
	}

	// 容器尚未创建（compose down 后输出为空）：stopped、无端口
	state, ports = parseStoreComposePs("")
	if strings.Compare(state, `stopped`) != 0 || len(ports) != 0 {
		t.Fatalf("空输出应判定为 stopped 无端口: %s %v", state, ports)
	}

	// 多端口乱序：升序排列；混入非法行忽略；宿主端口与容器端口一一对应
	multi := `{"Service":"a","State":"running","Publishers":[{"TargetPort":443,"PublishedPort":8443}]}
not-json
{"Service":"b","State":"running","Publishers":[{"TargetPort":80,"PublishedPort":8080},{"TargetPort":22,"PublishedPort":2222}]}
`
	state, ports = parseStoreComposePs(multi)
	if strings.Compare(state, `running`) != 0 {
		t.Fatalf("混合运行应判定为 running: %s", state)
	}
	if len(ports) != 3 {
		t.Fatalf("端口数应为 3: %v", ports)
	}
	want := []storeComposePort{{Published: 2222, Target: 22}, {Published: 8080, Target: 80}, {Published: 8443, Target: 443}}
	for i := range want {
		if ports[i] != want[i] {
			t.Fatalf("端口应按宿主端口升序并携带容器端口，第 %d 项 %v != %v", i, ports[i], want[i])
		}
	}
}

func TestResolveStorePortViews(t *testing.T) {
	// 规格声明：8080→http、8443→https、3306→tcp、5353→udp；未收录端口缺省 tcp
	types := map[string]string{`80`: `http`, `443`: `https`, `3306`: `tcp`, `5353`: `udp`}
	pubs := []storeComposePort{
		{Published: 2222, Target: 22},   // 未收录 → tcp
		{Published: 3306, Target: 3306}, // 数据库端口 → tcp
		{Published: 5353, Target: 5353}, // DNS 端口（UDP）→ udp
		{Published: 8080, Target: 80},   // Web 端口 → http
		{Published: 8443, Target: 443},  // Web 端口 → https
	}
	views := resolveStorePortViews(pubs, types)
	if len(views) != 5 {
		t.Fatalf("应返回 5 个端口视图: %v", views)
	}
	want := []struct {
		port int
		typ  string
	}{
		{2222, `tcp`}, {3306, `tcp`}, {5353, `udp`}, {8080, `http`}, {8443, `https`},
	}
	for i, w := range want {
		if views[i].Port != w.port || strings.Compare(views[i].Type, w.typ) != 0 {
			t.Fatalf("第 %d 项应为 %+v，实际 %+v", i, w, views[i])
		}
	}
	// 空映射：全部 tcp（安全兜底，不拼跳转 URL）
	blank := resolveStorePortViews([]storeComposePort{{Published: 8080, Target: 80}}, nil)
	if len(blank) != 1 || strings.Compare(blank[0].Type, `tcp`) != 0 {
		t.Fatalf("无映射时应全部 tcp: %v", blank)
	}
}

// TestNormalizePortsType [[ports]] 的 type 规范化：空 / 未知归为 tcp，
// http / https / udp 保留；协议为 udp 且未声明类型时按 udp 处理
func TestNormalizePortsType(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
compose = "services: {}\n"

[[ports]]
host      = "8080"
container = "80"
type      = "http"

[[ports]]
host      = "8443"
container = "443"
type      = "HTTPS"

[[ports]]
host      = "3306"
container = "3306"

[[ports]]
host      = "9000"
container = "9000"
type      = "weird"

[[ports]]
host      = "5353"
container = "5353"
protocol  = "udp"

[[ports]]
host      = "8888"
container = "8888"
type      = "udp"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if len(spec.Ports) != 6 {
		t.Fatalf("应解析出 6 个端口: %+v", spec.Ports)
	}
	want := []string{`http`, `https`, `tcp`, `tcp`, `udp`, `udp`}
	for i, typ := range want {
		if strings.Compare(spec.Ports[i].Type, typ) != 0 {
			t.Fatalf("第 %d 个端口类型应为 %s，实际 %s（全量 %+v）", i, typ, spec.Ports[i].Type, spec.Ports)
		}
	}
}

// TestStoreBinaryPortViews 二进制端口声明转端口视图：host 支持 ${VAR} 按 .env
// 插值（如 host = '${WEB_PORT}'），未解析出数值的声明跳过。
func TestStoreBinaryPortViews(t *testing.T) {
	ports := []StorePort{
		{Host: `${WEB_PORT}`, Type: `http`},
		{Host: `8080`, Type: `https`},
		{Host: `${MISSING_VAR}`, Type: `http`},
		{Host: `abc`, Type: `http`},
		{Host: `0`, Type: `http`},
		{Host: `53`, Protocol: `udp`, Type: ``},
	}
	env := map[string]string{`WEB_PORT`: `9871`}
	out := storeBinaryPortViews(ports, env)
	if len(out) != 3 {
		t.Fatalf("应解析出 3 个端口: %+v", out)
	}
	if out[0].Port != 9871 || strings.Compare(out[0].Type, `http`) != 0 {
		t.Fatalf("变量插值端口不符: %+v", out[0])
	}
	if out[1].Port != 8080 || strings.Compare(out[1].Type, `https`) != 0 {
		t.Fatalf("字面量端口不符: %+v", out[1])
	}
	if out[2].Port != 53 || strings.Compare(out[2].Type, `udp`) != 0 {
		t.Fatalf("缺省 udp 类型不符: %+v", out[2])
	}
}
