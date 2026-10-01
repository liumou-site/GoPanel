package upstream

import (
	"testing"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"
)

// 上游节点：dial 构建与节点清单解析（纯函数，无网络/数据库）。

func TestBuildDial(t *testing.T) {
	detail := buildDial([]*upstreamdata.Node{
		{Address: "10.0.0.1", Port: 8080, Weight: 1, Status: "on"},
		{Address: "10.0.0.2", Port: 8080, Weight: 2, Status: "on"},
	})
	if detail == nil || len(detail.Dials) == 0 {
		t.Fatalf("dial 不应为空: %+v", detail)
	}
	if len(detail.Nodes) != 2 {
		t.Fatalf("节点数应为 2，实际 %d", len(detail.Nodes))
	}
}

func TestBuildDialEmpty(t *testing.T) {
	detail := buildDial(nil)
	if detail == nil || len(detail.Dials) != 0 {
		t.Fatalf("空节点应返回空 dial: %+v", detail)
	}
}

func TestParseNodes(t *testing.T) {
	raw := `[{"address":"10.0.0.1","port":8080,"weight":1},{"address":"10.0.0.2","port":8080}]`
	nodes, err := ParseNodes(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("应解析 2 个节点，实际 %d", len(nodes))
	}
	if nodes[0].Address != "10.0.0.1" || nodes[0].Port != 8080 {
		t.Fatalf("首节点解析错误: %+v", nodes[0])
	}
}

func TestParseNodesInvalid(t *testing.T) {
	if _, err := ParseNodes("not-json"); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
	// 空输入返回空切片而非错误
	nodes, err := ParseNodes("")
	if err != nil || len(nodes) != 0 {
		t.Fatalf("空输入应返回空切片: %v %v", nodes, err)
	}
}
