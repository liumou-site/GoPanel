// transfer_parse.go 上游 CSV 导入的行解析与校验（供 transfer.go 调用）。
package upstream

import (
	"fmt"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"
)

// importRow CSV 一行的按列取值（越界取空串，容错列数不足的行）。
type importRow []string

func (r importRow) at(i int) string {
	if i < len(r) {
		return strings.TrimSpace(r[i])
	}
	return ``
}

// importInput 带 CSV 行号的导入入参（失败明细定位用）。
type importInput struct {
	*upstreamdata.SaveInput
	row   int
	Nodes []importNodeRow
}

// importNodeRow CSV 中的节点绑定行（节点字段 + 绑定权重/备用）。
type importNodeRow struct {
	Name     string
	Protocol string
	Address  string
	Port     int
	Weight   int
	Backup   string
	Status   string
}

// parseImportRecords 把 CSV 数据行聚合为按组的导入入参：
// 组字段非空（或节点字段非法悬空）开启新组，组字段为空沿用上一组；
// 节点行非法记录 failed 明细但不阻断后续行。返回按出现顺序的组列表。
func parseImportRecords(records [][]string) ([]*importInput, *upstreamdata.ImportResult) {
	result := &upstreamdata.ImportResult{Failed: []upstreamdata.ImportFailedRow{}}
	inputs := make([]*importInput, 0, len(records))
	var current *importInput

	appendNode := func(in *importInput, row importRow, line int) {
		node := parseNode(row)
		if reason := validateNode(node); strings.Compare(reason, ``) != 0 {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: reason})
			return
		}
		in.Nodes = append(in.Nodes, node)
	}

	for i, record := range records {
		line := i + 2 // 1 起行号且含表头行
		row := importRow(record)
		if isEmptyRow(row) {
			continue
		}
		name := row.at(0)
		if strings.Compare(name, ``) == 0 && current != nil {
			appendNode(current, row, line)
			continue
		}
		// 新组：校验组字段
		in, reason := parseGroup(row, line)
		if strings.Compare(reason, ``) != 0 {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: reason})
			current = nil
			continue
		}
		current = in
		inputs = append(inputs, current)
		if node := row.at(8); strings.Compare(node, ``) != 0 {
			appendNode(current, row, line)
		}
	}
	result.Total = len(inputs)
	return inputs, result
}

// isEmptyRow 整行全空（忽略行尾空串差异）。
func isEmptyRow(row importRow) bool {
	for _, cell := range row {
		if strings.Compare(strings.TrimSpace(cell), ``) != 0 {
			return false
		}
	}
	return true
}

// parseGroup 解析并校验组字段（前 8 列 + 末列负载均衡），非法返回原因文本。
func parseGroup(row importRow, line int) (*importInput, string) {
	name := row.at(0)
	if strings.Compare(name, ``) == 0 {
		return nil, fmt.Sprintf(`第 %d 行：上游名称为空（新组首行必须填写上游名称）`, line)
	}
	healthCheck := strings.ToLower(row.at(4))
	if !transferOnOff[healthCheck] {
		return nil, fmt.Sprintf(`第 %d 行：健康检查 %q 非法（on/off）`, line, healthCheck)
	}
	status := strings.ToLower(row.at(6))
	if !transferStatus[status] {
		return nil, fmt.Sprintf(`第 %d 行：状态 %q 非法（enabled/disabled）`, line, status)
	}
	loadBalance := strings.ToLower(row.at(15))
	if !transferLoadBalance[loadBalance] {
		return nil, fmt.Sprintf(`第 %d 行：负载均衡 %q 非法（round_robin/ip_hash/least_conn/random）`, line, loadBalance)
	}
	if strings.Compare(loadBalance, ``) == 0 {
		loadBalance = string(enum.LoadBalanceRoundRobin)
	}
	in := &importInput{SaveInput: &upstreamdata.SaveInput{
		Name:        name,
		Weight:      atoiDefault(row.at(1)),
		MaxFails:    atoiDefault(row.at(2)),
		FailTimeout: atoiDefault(row.at(3)),
		HealthCheck: enum.Switch(healthCheck),
		HealthPath:  firstNonEmpty(row.at(5), `/`),
		Status:      enum.Status(firstNonEmpty(status, `enabled`)),
		Remark:      row.at(7),
		LoadBalance: enum.LoadBalance(loadBalance),
	}, row: line}
	return in, ``
}

// parseNode 解析节点绑定字段（第 9-15 列，协议在节点列内）。
func parseNode(row importRow) importNodeRow {
	return importNodeRow{
		Name:     row.at(8),
		Protocol: strings.ToLower(row.at(9)),
		Address:  row.at(10),
		Port:     atoiDefault(row.at(11)),
		Weight:   atoiDefault(row.at(12)),
		Backup:   strings.ToLower(row.at(13)),
		Status:   strings.ToLower(row.at(14)),
	}
}

// validateNode 节点字段校验（协议合法、地址必填、端口范围、开关与状态取值）。
func validateNode(node importNodeRow) string {
	protocol := upstreamdata.NodeProtocol(node.Protocol).Normalize()
	if !protocol.Valid() {
		return fmt.Sprintf(`节点 %q：协议 %q 不支持（http/https/grpc/tcp）`, node.Name, node.Protocol)
	}
	if strings.Compare(strings.TrimSpace(node.Address), ``) == 0 {
		return fmt.Sprintf(`节点 %q：节点地址为空`, node.Name)
	}
	if node.Port < 0 || node.Port > 65535 {
		return fmt.Sprintf(`节点 %q：端口超出范围（1-65535）`, node.Address)
	}
	if !transferOnOff[node.Backup] {
		return fmt.Sprintf(`节点 %q：备用节点 %q 非法（on/off）`, node.Address, node.Backup)
	}
	if !transferStatus[node.Status] {
		return fmt.Sprintf(`节点 %q：状态 %q 非法（enabled/disabled）`, node.Address, node.Status)
	}
	return ``
}

// atoiDefault 整数解析（空/非法返回 0，默认值由 ApplyDefaults 兜底）。
func atoiDefault(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return v
}

// firstNonEmpty 返回首个非空值。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.Compare(strings.TrimSpace(v), ``) != 0 {
			return v
		}
	}
	return ``
}
