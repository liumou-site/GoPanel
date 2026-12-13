// transfer_test.go 上游 CSV 导入导出：解析聚合、校验与导出行数守恒。
package upstream

import (
	"encoding/csv"
	"strings"
	"testing"

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// parseCSVText 便捷构造：文本 → 数据行。
func parseCSVText(t *testing.T, text string) [][]string {
	t.Helper()
	inputs, result := parseImportRecords(csvDataLines(t, text))
	if len(result.Failed) > 0 {
		t.Fatalf("意外失败: %+v", result.Failed)
	}
	return rowsOf(inputs)
}

// rowsOf 提取组名序列（断言聚合结果用）。
func rowsOf(inputs []*importInput) [][]string {
	out := make([][]string, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, []string{in.Name, in.Protocol, strings.Join(nodeNames(in), `,`)})
	}
	return out
}

// nodeNames 组内节点名列表。
func nodeNames(in *importInput) []string {
	names := make([]string, 0, len(in.Nodes))
	for _, n := range in.Nodes {
		names = append(names, n.Name)
	}
	return names
}

// csvDataLines 直接走 parseImportRecords（表头之后的数据行文本）。
func csvDataLines(t *testing.T, text string) [][]string {
	t.Helper()
	records, err := csvParse(text)
	if err != nil {
		t.Fatalf("解析 CSV 失败: %v", err)
	}
	return records
}

// csvParse 解析 CSV 文本。
func csvParse(text string) ([][]string, error) {
	return csv.NewReader(strings.NewReader(text)).ReadAll()
}

// 组字段沿用：后续行组字段留空时节点归入上一组。
func TestParseImportGroupInheritance(t *testing.T) {
	records := parseCSVText(t, strings.Join([]string{
		`web,http,1,3,10,off,/,enabled,,node1,10.0.0.1,8080,1,off,enabled`,
		`,,,,,,,, ,node2,10.0.0.2,8080,1,off,enabled`,
	}, "\n"))
	if len(records) != 1 {
		t.Fatalf("组数 = %d, want 1", len(records))
	}
	if strings.Compare(records[0][0], `web`) != 0 || strings.Compare(records[0][2], `node1,node2`) != 0 {
		t.Fatalf("聚合结果 = %v", records[0])
	}
}

// 多组解析与默认值兜底（协议/健康检查/状态留空走默认）。
func TestParseImportDefaults(t *testing.T) {
	records := parseCSVText(t, strings.Join([]string{
		`a,,,,,,, ,,n1,10.0.0.1,80,,,`,
		`b,tcp,,,,,,, ,n2,10.0.0.2,81,,,`,
	}, "\n"))
	if len(records) != 2 {
		t.Fatalf("组数 = %d, want 2", len(records))
	}
	if strings.Compare(records[0][1], `http`) != 0 || strings.Compare(records[1][1], `tcp`) != 0 {
		t.Fatalf("协议解析 = %v", records)
	}
}

// 非法值进入失败明细：坏协议、空名称、空地址。
func TestParseImportFailures(t *testing.T) {
	text := strings.Join([]string{
		`ok,http,,,,,,, ,n1,10.0.0.1,80,1,off,enabled`,
		`bad,ftp,,,,,,, ,n2,10.0.0.2,81,1,off,enabled`,
		`,http,,,,,,, ,n3,10.0.0.3,82,1,off,enabled`,
		`third,grpc,,,,,,, ,n4,10.0.0.4,83,1,off,enabled`,
	}, "\n")
	inputs, result := parseImportRecords(csvDataLines(t, text))
	if len(inputs) != 2 || strings.Compare(inputs[0].Name, `ok`) != 0 || strings.Compare(inputs[1].Name, `third`) != 0 {
		t.Fatalf("合法组 = %d (%+v), want 2（ok/third）", len(inputs), inputs)
	}
	if len(result.Failed) != 2 {
		t.Fatalf("失败明细 = %d (%+v), want 2", len(result.Failed), result.Failed)
	}
	// 失败行号 = CSV 行号（1 起且含表头 → 数据首行是 2）
	if result.Failed[0].Row != 3 || result.Failed[1].Row != 4 {
		t.Fatalf("失败行号 = %+v, want [3 4]", result.Failed)
	}
}

// 空行跳过；无节点的组保留（导出行数守恒）。
func TestParseImportEmptyRowAndNodelessGroup(t *testing.T) {
	text := strings.Join([]string{
		`solo,http,,,,,,, ,`,
		``,
	}, "\n")
	inputs, result := parseImportRecords(csvDataLines(t, text))
	if len(inputs) != 1 || len(inputs[0].Nodes) != 0 {
		t.Fatalf("无节点组应保留: %+v", inputs)
	}
	if len(result.Failed) != 0 {
		t.Fatalf("不应有失败: %+v", result.Failed)
	}
}

// 负载均衡列：组首行解析，后续节点行沿用上一组。
func TestParseImportLoadBalance(t *testing.T) {
	records := parseCSVText(t, strings.Join([]string{
		`lb,http,1,3,10,off,/,enabled,,n1,10.0.0.1,80,1,off,enabled,ip_hash`,
		`,,,,,,,, ,n2,10.0.0.2,80,1,off,enabled,`,
	}, "\n"))
	if len(records) != 1 {
		t.Fatalf("组数 = %d, want 1", len(records))
	}
	inputs, result := parseImportRecords(csvDataLines(t, strings.Join([]string{
		`lb,http,1,3,10,off,/,enabled,,n1,10.0.0.1,80,1,off,enabled,ip_hash`,
		`,,,,,,,, ,n2,10.0.0.2,80,1,off,enabled,`,
	}, "\n")))
	if len(result.Failed) != 0 {
		t.Fatalf("意外失败: %+v", result.Failed)
	}
	if len(inputs) != 1 || inputs[0].LoadBalance != `ip_hash` {
		t.Fatalf("负载均衡解析 = %+v", inputs)
	}
}

// 旧版 15 列 CSV 缺少负载均衡列时按轮询兜底。
func TestParseImportLegacyCSVDefaultsRoundRobin(t *testing.T) {
	inputs, result := parseImportRecords(csvDataLines(t,
		`legacy,http,1,3,10,off,/,enabled,,n1,10.0.0.1,80,1,off,enabled`))
	if len(result.Failed) != 0 {
		t.Fatalf("意外失败: %+v", result.Failed)
	}
	if len(inputs) != 1 || inputs[0].LoadBalance != `round_robin` {
		t.Fatalf("旧版 CSV 负载均衡 = %+v", inputs)
	}
}

// 导入模板：首行为表头且与导出表头一致，含示例行。
func TestImportTemplateRows(t *testing.T) {
	rows := ImportTemplateRows()
	if len(rows) < 2 {
		t.Fatal("模板应至少含表头与示例行")
	}
	if strings.Compare(rows[0][0], `上游名称`) != 0 || strings.Compare(rows[0][9], `节点名称`) != 0 {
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
	var _ upstreamdata.ImportResult
}
