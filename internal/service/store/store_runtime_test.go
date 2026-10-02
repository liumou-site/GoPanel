package service

import "testing"

func TestParseStoreComposePs(t *testing.T) {
	// 真实 compose v2 输出样例：两个服务（nginx 发布 18080，redis 未发布端口），
	// 发布端口会按 IPv4/IPv6 各出一条 Publisher，需要按端口号去重
	running := `{"Service":"web","State":"running","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":18080,"Protocol":"tcp"},{"URL":"::","TargetPort":80,"PublishedPort":18080,"Protocol":"tcp"}]}
{"Service":"db","State":"running","Publishers":null}
`
	state, ports := parseStoreComposePs(running)
	if state != `running` {
		t.Fatalf("运行中应判定为 running: %s", state)
	}
	if len(ports) != 1 || ports[0] != 18080 {
		t.Fatalf("端口应去重为 [18080]: %v", ports)
	}

	// 全部停止（exited）：仍能读到端口配置
	exited := `{"Service":"web","State":"exited","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":18080}]}
{"Service":"db","State":"exited","Publishers":null}
`
	state, ports = parseStoreComposePs(exited)
	if state != `stopped` {
		t.Fatalf("全部退出应判定为 stopped: %s", state)
	}
	if len(ports) != 1 || ports[0] != 18080 {
		t.Fatalf("停止状态端口应保留: %v", ports)
	}

	// 容器尚未创建（compose down 后输出为空）：stopped、无端口
	state, ports = parseStoreComposePs("")
	if state != `stopped` || len(ports) != 0 {
		t.Fatalf("空输出应判定为 stopped 无端口: %s %v", state, ports)
	}

	// 多端口乱序：升序排列；混入非法行忽略
	multi := `{"Service":"a","State":"running","Publishers":[{"TargetPort":443,"PublishedPort":8443}]}
not-json
{"Service":"b","State":"running","Publishers":[{"TargetPort":80,"PublishedPort":8080},{"TargetPort":22,"PublishedPort":2222}]}
`
	state, ports = parseStoreComposePs(multi)
	if state != `running` {
		t.Fatalf("混合运行应判定为 running: %s", state)
	}
	if len(ports) != 3 || ports[0] != 2222 || ports[1] != 8080 || ports[2] != 8443 {
		t.Fatalf("端口应升序 [2222 8080 8443]: %v", ports)
	}
}
