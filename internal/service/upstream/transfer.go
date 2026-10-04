// transfer.go 上游批量导入 / 导出（CSV）。
//
// CSV 采用「每行一个节点绑定」的扁平布局：前 9 列为上游组字段（每组首行
// 必填，后续行留空沿用上一组），后 6 列为节点绑定字段（节点按名称/地址
// 引用或创建，权重与备用节点在绑定上配置）。UTF-8 BOM 由 handler 写出侧
// 负责（Excel 识别中文表头）；本文件只处理 UTF-8 文本。
//
// 导入语义：按「上游名称」去重——同名上游已存在时整组跳过（不覆盖既有
// 配置），其余逐组走 Create（与手工新建同一校验与事务）；单行节点非法只
// 记失败明细，不阻断其他组。节点资源按地址+端口复用（无则创建）。
package upstream

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"
)

// CSV 列定义（导出表头与导入模板一致；列顺序即解析顺序）。
var transferHeaders = []string{
	`上游名称`, `协议`, `默认权重`, `最大失败次数`, `失败超时(秒)`,
	`健康检查`, `健康检查路径`, `状态`, `备注`,
	`节点名称`, `节点地址`, `端口`, `绑定权重`, `备用节点`, `节点状态`,
}

// 协议与开关字段的合法取值。
var (
	transferProtocols = map[string]bool{`http`: true, `https`: true, `grpc`: true, `tcp`: true}
	transferOnOff     = map[string]bool{`on`: true, `off`: true, ``: true}
	transferStatus    = map[string]bool{`enabled`: true, `disabled`: true, ``: true}
)

// ExportRows 导出全部上游及其节点绑定为 CSV 行（首行为表头）。
func (s *Service) ExportRows() ([][]string, error) {
	rows, _, err := s.List(&upstreamdata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	out := [][]string{transferHeaders}
	for _, item := range rows {
		detail, err := s.Get(item.Id)
		if err != nil {
			return nil, err
		}
		for i := range detail.Nodes {
			node := detail.Nodes[i]
			// 组字段仅写在每组首行；后续行留空，导入时沿用上一组
			group := []string{"", "", "", "", "", "", "", "", ""}
			if i == 0 {
				group = []string{
					detail.Name, detail.Protocol,
					strconv.Itoa(detail.Weight), strconv.Itoa(detail.MaxFails),
					strconv.Itoa(detail.FailTimeout), detail.HealthCheck,
					detail.HealthPath, detail.Status, detail.Remark,
				}
			}
			out = append(out, append(group,
				node.Name, node.Address, strconv.Itoa(node.Port),
				strconv.Itoa(node.Weight), node.Backup, node.Status,
			))
		}
		// 无节点的上游也导出一行（节点列留空），保证导出/导入行数守恒
		if len(detail.Nodes) == 0 {
			out = append(out, []string{
				detail.Name, detail.Protocol,
				strconv.Itoa(detail.Weight), strconv.Itoa(detail.MaxFails),
				strconv.Itoa(detail.FailTimeout), detail.HealthCheck,
				detail.HealthPath, detail.Status, detail.Remark,
				``, ``, ``, ``, ``, ``,
			})
		}
	}
	return out, nil
}

// ImportTemplateRows 导入模板（表头 + 示例行，说明填写规则）。
func ImportTemplateRows() [][]string {
	return [][]string{
		transferHeaders,
		{`web`, `http`, `1`, `3`, `10`, `off`, `/`, `enabled`, `示例：每组首行填上游字段`,
			`node1`, `10.0.0.1`, `8080`, `1`, `off`, `enabled`},
		{``, ``, ``, ``, ``, ``, ``, ``, `示例：后续行组字段留空=沿用上一组`,
			`node2`, `10.0.0.2`, `8080`, `2`, `off`, `enabled`},
	}
}

// importRow CSV 一行的按列取值（越界取空串，容错列数不足的行）。
type importRow []string

func (r importRow) at(i int) string {
	if i < len(r) {
		return strings.TrimSpace(r[i])
	}
	return ``
}

// Import 解析 CSV 并批量创建上游，返回导入结果统计。
func (s *Service) Import(r io.Reader) (*upstreamdata.ImportResult, error) {
	records, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf(`解析 CSV 失败: %v`, err)
	}
	if len(records) < 2 {
		return nil, berrors.ErrInvalidInput
	}
	inputs, result := parseImportRecords(records[1:])
	for _, in := range inputs {
		if err := s.importGroup(in, result); err != nil {
			if errors.Is(err, berrors.ErrConflict) {
				result.Skipped++
				continue
			}
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
				Row: in.row, Reason: err.Error(),
			})
			continue
		}
		result.Created++
	}
	return result, nil
}

// importGroup 导入单个上游组：先确保节点资源存在（按地址+端口复用），
// 再以绑定方式创建上游（同名已存在由调用方跳过）。
func (s *Service) importGroup(in *importInput, result *upstreamdata.ImportResult) error {
	bindings := make([]upstreamdata.NodeBindInput, 0, len(in.Nodes))
	for _, node := range in.Nodes {
		nodeId, _, err := s.EnsureNode(node.Name, node.Address, node.Port, ``, `上游导入创建`, node.Status)
		if err != nil {
			return fmt.Errorf(`节点 %s:%d 创建失败: %v`, node.Address, node.Port, err)
		}
		bindings = append(bindings, upstreamdata.NodeBindInput{
			NodeId: nodeId, Weight: node.Weight, Backup: node.Backup,
		})
	}
	_, err := s.Create(&upstreamdata.SaveInput{
		Name:        in.Name,
		Protocol:    in.Protocol,
		Weight:      in.Weight,
		MaxFails:    in.MaxFails,
		FailTimeout: in.FailTimeout,
		HealthCheck: in.HealthCheck,
		HealthPath:  in.HealthPath,
		Status:      in.Status,
		Remark:      in.Remark,
		Bindings:    bindings,
	})
	return err
}

// importInput 带 CSV 行号的导入入参（失败明细定位用）。
type importInput struct {
	*upstreamdata.SaveInput
	row   int
	Nodes []importNodeRow
}

// importNodeRow CSV 中的节点绑定行（节点字段 + 绑定权重/备用）。
type importNodeRow struct {
	Name    string
	Address string
	Port    int
	Weight  int
	Backup  string
	Status  string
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
		if reason := validateNode(node); reason != `` {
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
		if name == `` && current != nil {
			appendNode(current, row, line)
			continue
		}
		// 新组：校验组字段
		in, reason := parseGroup(row, line)
		if reason != `` {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: reason})
			current = nil
			continue
		}
		current = in
		inputs = append(inputs, current)
		if node := row.at(10); node != `` {
			appendNode(current, row, line)
		}
	}
	result.Total = len(inputs)
	return inputs, result
}

// isEmptyRow 整行全空（忽略行尾空串差异）。
func isEmptyRow(row importRow) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != `` {
			return false
		}
	}
	return true
}

// parseGroup 解析并校验组字段（前 9 列），非法返回原因文本。
func parseGroup(row importRow, line int) (*importInput, string) {
	name := row.at(0)
	if name == `` {
		return nil, fmt.Sprintf(`第 %d 行：上游名称为空（新组首行必须填写上游名称）`, line)
	}
	protocol := strings.ToLower(row.at(1))
	if protocol == `` {
		protocol = `http`
	}
	if !transferProtocols[protocol] {
		return nil, fmt.Sprintf(`第 %d 行：协议 %q 不支持（http/https/grpc/tcp）`, line, protocol)
	}
	healthCheck := strings.ToLower(row.at(5))
	if !transferOnOff[healthCheck] {
		return nil, fmt.Sprintf(`第 %d 行：健康检查 %q 非法（on/off）`, line, healthCheck)
	}
	status := strings.ToLower(row.at(7))
	if !transferStatus[status] {
		return nil, fmt.Sprintf(`第 %d 行：状态 %q 非法（enabled/disabled）`, line, status)
	}
	in := &importInput{SaveInput: &upstreamdata.SaveInput{
		Name:        name,
		Protocol:    protocol,
		Weight:      atoiDefault(row.at(2)),
		MaxFails:    atoiDefault(row.at(3)),
		FailTimeout: atoiDefault(row.at(4)),
		HealthCheck: healthCheck,
		HealthPath:  firstNonEmpty(row.at(6), `/`),
		Status:      firstNonEmpty(status, `enabled`),
		Remark:      row.at(8),
	}, row: line}
	return in, ``
}

// parseNode 解析节点绑定字段（第 10-15 列）。
func parseNode(row importRow) importNodeRow {
	return importNodeRow{
		Name:    row.at(9),
		Address: row.at(10),
		Port:    atoiDefault(row.at(11)),
		Weight:  atoiDefault(row.at(12)),
		Backup:  strings.ToLower(row.at(13)),
		Status:  strings.ToLower(row.at(14)),
	}
}

// validateNode 节点字段校验（地址必填、端口范围、开关与状态取值）。
func validateNode(node importNodeRow) string {
	if strings.TrimSpace(node.Address) == `` {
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
		if strings.TrimSpace(v) != `` {
			return v
		}
	}
	return ``
}
