// node_transfer_test.go 后端节点 CSV 导入解析与模板/表头一致性。
package upstream

import (
	"encoding/csv"
	"strings"
	"testing"
)

// csvParse 测试辅助：CSV 文本 → 记录行。
func csvParse(text string) ([][]string, error) {
	return csv.NewReader(strings.NewReader(text)).ReadAll()
}

// parseNodeRows 便捷构造：CSV 文本 → 逐行解析结果。
func parseNodeRows(t *testing.T, text string) []string {
	t.Helper()
	records, err := csvParse(text)
	if err != nil {
		t.Fatalf("解析 CSV 失败: %v", err)
	}
	reasons := make([]string, 0, len(records))
	for _, record := range records {
		node, reason := parseNodeRow(importRow(record))
		if strings.Compare(reason, ``) != 0 {
			reasons = append(reasons, reason)
			continue
		}
		reasons = append(reasons, node.Name+`|`+string(node.Protocol)+`|`+node.Address+`|`+string(node.Status))
	}
	return reasons
}

// 合法行：协议/必填项解析 + 状态留空默认 enabled。
func TestParseNodeRowDefaults(t *testing.T) {
	got := parseNodeRows(t, strings.Join([]string{
		`node1,http,10.0.0.1,8080,enabled,备注,`,
		`node2,https,10.0.0.2,8443,,,app-x`,
		`node3,,10.0.0.3,80,,,`,
	}, "\n"))
	want := []string{
		`node1|http|10.0.0.1|enabled`,
		`node2|https|10.0.0.2|enabled`,
		`node3|http|10.0.0.3|enabled`,
	}
	if len(got) != len(want) {
		t.Fatalf("解析结果 = %v, want %v", got, want)
	}
	for i := range want {
		if strings.Compare(got[i], want[i]) != 0 {
			t.Fatalf("第 %d 行 = %q, want %q", i+1, got[i], want[i])
		}
	}
}

// 非法行：名称/地址为空、端口越界、状态非法、协议非法 —— 逐条给出原因且不阻断其他行。
func TestParseNodeRowFailures(t *testing.T) {
	got := parseNodeRows(t, strings.Join([]string{
		`,http,10.0.0.1,8080,enabled,,`,
		`node2,http,,8080,enabled,,`,
		`node3,http,10.0.0.3,70000,enabled,,`,
		`node4,http,10.0.0.4,8080,on,,`,
		`node5,ftp,10.0.0.5,8080,enabled,,`,
		`ok,http,10.0.0.9,80,disabled,,`,
	}, "\n"))
	if len(got) != 6 {
		t.Fatalf("解析行数 = %d, want 6", len(got))
	}
	wantReasons := []string{
		`节点名称为空`,
		`节点 "node2"：节点地址为空`,
		`节点 "node3"：端口超出范围（1-65535）`,
		`节点 "node4"：状态 "on" 非法（enabled/disabled）`,
		`节点 "node5"：协议 "ftp" 不支持（http/https/grpc/tcp）`,
	}
	for i, want := range wantReasons {
		if strings.Compare(got[i], want) != 0 {
			t.Fatalf("第 %d 行原因 = %q, want %q", i+1, got[i], want)
		}
	}
	if strings.Compare(got[5], `ok|http|10.0.0.9|disabled`) != 0 {
		t.Fatalf("合法行被误判：%q", got[5])
	}
}

// 旧版无协议列 CSV 转换后按 http 回灌。
func TestNormalizeNodeTransferRecords(t *testing.T) {
	records := [][]string{
		{`节点名称`, `节点地址`, `端口`, `状态`, `备注`, `来源应用`},
		{`legacy`, `10.0.0.1`, `8080`, `enabled`, `旧版`, ``},
	}
	normalized := normalizeNodeTransferRecords(records)
	if len(normalized) != 2 || len(normalized[0]) != 7 {
		t.Fatalf("旧版表头未转换: %v", normalized[0])
	}
	node, reason := parseNodeRow(importRow(normalized[1]))
	if strings.Compare(reason, ``) != 0 || node.Protocol != `http` {
		t.Fatalf("旧版节点行转换异常: node=%+v reason=%q", node, reason)
	}
}

// 导入模板：表头与导出表头一致，且示例行覆盖留空默认。
func TestNodeImportTemplateRows(t *testing.T) {
	rows := NodeImportTemplateRows()
	if len(rows) != 3 {
		t.Fatalf("模板行数 = %d, want 3", len(rows))
	}
	if len(rows[0]) != len(nodeTransferHeaders) {
		t.Fatalf("模板表头列数 = %d, want %d", len(rows[0]), len(nodeTransferHeaders))
	}
	if strings.Compare(rows[0][0], `节点名称`) != 0 || strings.Compare(rows[0][1], `节点协议`) != 0 {
		t.Fatalf("模板表头 = %v", rows[0])
	}
	for i, row := range rows {
		if len(row) != len(nodeTransferHeaders) {
			t.Fatalf("模板第 %d 行列数 = %d, want %d", i, len(row), len(nodeTransferHeaders))
		}
	}
}

// 导出表头只含人工维护字段：自动检测/派生值（在线状态、绑定上游数）不入表，
// 否则原样回灌会把某次探测结果当成事实写回库。
func TestNodeTransferHeadersExcludeAutoFields(t *testing.T) {
	want := map[string]bool{
		`节点名称`: true, `节点协议`: true, `节点地址`: true, `端口`: true,
		`状态`: true, `备注`: true, `来源应用`: true,
	}
	if len(nodeTransferHeaders) != len(want) {
		t.Fatalf("导出列数 = %d, want %d: %v", len(nodeTransferHeaders), len(want), nodeTransferHeaders)
	}
	for _, h := range nodeTransferHeaders {
		if !want[h] {
			t.Fatalf("导出列 %q 不应出现（自动检测值不入导入导出字段）", h)
		}
	}
}
