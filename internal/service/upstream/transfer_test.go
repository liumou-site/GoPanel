// transfer_test.go 上游 CSV 导入导出：解析聚合、校验与导出行数守恒。
package upstream

import (
	"strings"
	"testing"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// parseTransferRows 便捷构造：数据行 → 聚合结果（不应出现失败明细）。
func parseTransferRows(t *testing.T, rows [][]string) []*importInput {
	t.Helper()
	inputs, result := parseImportRecords(rows)
	if len(result.Failed) > 0 {
		t.Fatalf("意外失败: %+v", result.Failed)
	}
	return inputs
}

// nodeNames 组内节点名列表。
func nodeNames(in *importInput) []string {
	names := make([]string, 0, len(in.Nodes))
	for _, n := range in.Nodes {
		names = append(names, n.Name)
	}
	return names
}

// transferDataRow 按新布局拼一行数据（组字段 8 列 + 节点字段 7 列 + 可选负载均衡）。
func transferDataRow(group []string, node []string, loadBalance ...string) []string {
	row := make([]string, 0, 16)
	row = append(row, group...)
	row = append(row, node...)
	if len(loadBalance) > 0 {
		row = append(row, loadBalance[0])
	}
	return row
}

// 组字段沿用：后续行组字段留空时节点归入上一组。
func TestParseImportGroupInheritance(t *testing.T) {
	rows := parseTransferRows(t, [][]string{
		transferDataRow([]string{`web`, `1`, `3`, `10`, `off`, `/`, `enabled`, ``},
			[]string{`node1`, `http`, `10.0.0.1`, `8080`, `1`, `off`, `enabled`}),
		transferDataRow([]string{``, ``, ``, ``, ``, ``, ``, ``},
			[]string{`node2`, `https`, `10.0.0.2`, `8080`, `1`, `off`, `enabled`}),
	})
	if len(rows) != 1 {
		t.Fatalf("组数 = %d, want 1", len(rows))
	}
	if strings.Compare(rows[0].Name, `web`) != 0 || strings.Compare(strings.Join(nodeNames(rows[0]), `,`), `node1,node2`) != 0 {
		t.Fatalf("聚合结果 = %+v", rows[0])
	}
}

// 多组解析与默认值兜底（节点协议 / 健康检查 / 状态留空走默认）。
func TestParseImportDefaults(t *testing.T) {
	rows := parseTransferRows(t, [][]string{
		transferDataRow([]string{`a`, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n1`, ``, `10.0.0.1`, `80`, ``, ``, ``}),
		transferDataRow([]string{`b`, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n2`, `https`, `10.0.0.2`, `81`, ``, ``, ``}),
	})
	if len(rows) != 2 {
		t.Fatalf("组数 = %d, want 2", len(rows))
	}
	if strings.Compare(rows[0].Nodes[0].Protocol, ``) != 0 || strings.Compare(rows[1].Nodes[0].Protocol, `https`) != 0 {
		t.Fatalf("节点协议解析 = %v", rows)
	}
	if rows[0].HealthCheck != `` || rows[0].Status != `enabled` {
		t.Fatalf("组默认值 = %+v", rows[0].SaveInput)
	}
}

// 非法值进入失败明细：节点协议非法、上游名称空、节点地址空。
func TestParseImportFailures(t *testing.T) {
	inputs, result := parseImportRecords([][]string{
		transferDataRow([]string{`ok`, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n1`, `http`, `10.0.0.1`, `80`, `1`, `off`, `enabled`}),
		transferDataRow([]string{`bad`, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n2`, `ftp`, `10.0.0.2`, `81`, `1`, `off`, `enabled`}),
		transferDataRow([]string{``, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n3`, `http`, `10.0.0.3`, `82`, `1`, `off`, `enabled`}),
		transferDataRow([]string{`third`, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n4`, `http`, ``, `83`, `1`, `off`, `enabled`}),
	})
	if len(inputs) != 3 || strings.Compare(inputs[0].Name, `ok`) != 0 || strings.Compare(inputs[1].Name, `bad`) != 0 || strings.Compare(inputs[2].Name, `third`) != 0 {
		t.Fatalf("解析组 = %d (%+v), want 3（ok/bad/third）", len(inputs), inputs)
	}
	if len(result.Failed) != 2 {
		t.Fatalf("失败明细 = %d (%+v), want 2", len(result.Failed), result.Failed)
	}
	// 失败行号 = CSV 行号（1 起且含表头 → 数据首行是 2）
	if result.Failed[0].Row != 3 || result.Failed[1].Row != 5 {
		t.Fatalf("失败行号 = %+v, want [3 5]", result.Failed)
	}
}

// 空行跳过；无节点的组保留（导出行数守恒）。
func TestParseImportEmptyRowAndNodelessGroup(t *testing.T) {
	inputs, result := parseImportRecords([][]string{
		transferDataRow([]string{`solo`, ``, ``, ``, ``, ``, ``, ``}, nil),
		{},
	})
	if len(inputs) != 1 || len(inputs[0].Nodes) != 0 {
		t.Fatalf("无节点组应保留: %+v", inputs)
	}
	if len(result.Failed) != 0 {
		t.Fatalf("不应有失败: %+v", result.Failed)
	}
}

// 负载均衡列：组首行解析，后续节点行沿用上一组。
func TestParseImportLoadBalance(t *testing.T) {
	inputs, result := parseImportRecords([][]string{
		transferDataRow([]string{`lb`, `1`, `3`, `10`, `off`, `/`, `enabled`, ``},
			[]string{`n1`, `http`, `10.0.0.1`, `80`, `1`, `off`, `enabled`}, `ip_hash`),
		transferDataRow([]string{``, ``, ``, ``, ``, ``, ``, ``},
			[]string{`n2`, `http`, `10.0.0.2`, `80`, `1`, `off`, `enabled`}),
	})
	if len(result.Failed) != 0 {
		t.Fatalf("意外失败: %+v", result.Failed)
	}
	if len(inputs) != 1 || inputs[0].LoadBalance != `ip_hash` {
		t.Fatalf("负载均衡解析 = %+v", inputs)
	}
}

// 旧版 15 列 CSV（组级协议列）导入前应转换为节点协议列，不丢协议。
func TestNormalizeLegacyTransferRows(t *testing.T) {
	records := [][]string{
		{
			`上游名称`, `协议`, `默认权重`, `最大失败次数`, `失败超时(秒)`,
			`健康检查`, `健康检查路径`, `状态`, `备注`,
			`节点名称`, `节点地址`, `端口`, `绑定权重`, `备用节点`, `节点状态`,
		},
		{`legacy`, `https`, `1`, `3`, `10`, `off`, `/`, `enabled`, ``, `n1`, `10.0.0.1`, `80`, `1`, `off`, `enabled`},
		{``, ``, ``, ``, ``, ``, ``, ``, ``, `n2`, `10.0.0.2`, `80`, `1`, `off`, `enabled`},
	}
	normalized := normalizeTransferRecords(records)
	if len(normalized) != 3 || len(normalized[0]) != 16 {
		t.Fatalf("旧版表头未转换: %v", normalized[0])
	}
	inputs, result := parseImportRecords(normalized[1:])
	if len(result.Failed) != 0 || len(inputs) != 1 {
		t.Fatalf("旧版导入失败: %+v / %+v", result.Failed, inputs)
	}
	if len(inputs[0].Nodes) != 2 {
		t.Fatalf("旧版节点数 = %d, want 2", len(inputs[0].Nodes))
	}
	for _, node := range inputs[0].Nodes {
		if strings.Compare(node.Protocol, `https`) != 0 {
			t.Fatalf("旧版组协议未下沉到节点: %+v", node)
		}
	}
}

// 导入模板：首行为表头且与导出表头一致，含示例行。
func TestImportTemplateRows(t *testing.T) {
	rows := ImportTemplateRows()
	if len(rows) < 2 {
		t.Fatal("模板应至少含表头与示例行")
	}
	if strings.Compare(rows[0][0], `上游名称`) != 0 || strings.Compare(rows[0][8], `节点名称`) != 0 {
		t.Fatalf("模板表头 = %v", rows[0])
	}
}

// 导出：无节点的上游单独一行（组字段齐全、节点列留空）。
func TestExportNodelessGroupShape(t *testing.T) {
	// 直接校验导出行组装逻辑不触发（依赖 DB 的完整导出在 handler 层覆盖）；
	// 这里只锁定模板与表头的一致性
	if len(transferHeaders) != 16 {
		t.Fatalf("表头列数 = %d, want 16", len(transferHeaders))
	}
	if strings.Compare(transferHeaders[15], `负载均衡`) != 0 {
		t.Fatalf("末列应为负载均衡，实际 %q", transferHeaders[15])
	}
	if strings.Compare(transferHeaders[9], `节点协议`) != 0 {
		t.Fatalf("节点协议列位置错误: %v", transferHeaders)
	}
	var _ upstreamdata.ImportResult
}
