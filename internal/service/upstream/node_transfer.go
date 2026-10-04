// node_transfer.go 后端节点批量导入 / 导出（CSV）。
//
// 与上游导入导出（transfer.go）同一份格式口径：CSV 每行一个节点，
// 扁平布局，列为「节点字段 + 来源应用」——节点是全局基础资源，
// 没有上游那样的分组层级，因此不需要组字段沿用规则。
//
// 导出附带「绑定上游数」与「在线状态」两列：前者是绑定关系统计、后者由
// 探活维护，导入时一律忽略——导出文件因此可原样回灌（导出即备份），
// 也不会把读出来的在线状态当成事实写回库。
//
// 导入语义：按「节点名称」去重——同名节点已存在时跳过，不覆盖既有配置
// （与上游导入一致）。
package upstream

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	upstreamdata "cnb.cool/liumou.site/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou.site/GoPanel/internal/errors"

	logger "cnb.cool/liumou.site/GoPanel/internal/log"

	"go.uber.org/zap"
)

// nodeTransferHeaders 节点 CSV 列定义（导出表头与导入模板一致；列顺序即解析顺序）。
var nodeTransferHeaders = []string{
	`节点名称`, `节点地址`, `端口`, `状态`, `备注`, `来源应用`, `绑定上游数`, `在线状态`,
}

// NodeExportRows 导出全部后端节点为 CSV 行（首行为表头，节点按 id 升序）。
func (s *Service) NodeExportRows() ([][]string, error) {
	rows, _, err := s.Nodes(&upstreamdata.NodeQueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	uuids := make([]string, 0, len(rows))
	for _, node := range rows {
		uuids = append(uuids, node.Uuid)
	}
	counts, err := s.bind.CountByNodeUuids(uuids)
	if err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(rows)+1)
	out = append(out, nodeTransferHeaders)
	for _, node := range rows {
		out = append(out, []string{
			node.Name, node.Address, strconv.Itoa(node.Port),
			node.Status, node.Remark, node.AppIdent,
			strconv.FormatInt(counts[node.Uuid], 10),
			transferOnlineLabel(node.Online),
		})
	}
	logger.Info(`导出后端节点`, zap.Int(`total`, len(rows)))
	return out, nil
}

// transferOnlineLabel 在线状态的中文展示（导出供人阅读，导入忽略该列）。
func transferOnlineLabel(online string) string {
	switch online {
	case `on`:
		return `在线`
	case `off`:
		return `离线`
	default:
		return `未探测`
	}
}

// NodeImportTemplateRows 节点导入模板（表头 + 示例行，说明填写规则）。
func NodeImportTemplateRows() [][]string {
	return [][]string{
		nodeTransferHeaders,
		{`node1`, `10.0.0.1`, `8080`, `enabled`, `示例：状态可填 enabled/disabled`, ``, ``, ``},
		{`node2`, `10.0.0.2`, `8080`, ``, `示例：状态留空默认 enabled`, ``, ``, ``},
	}
}

// NodeImport 解析 CSV 并批量创建后端节点，返回导入统计。
func (s *Service) NodeImport(r io.Reader) (*upstreamdata.ImportResult, error) {
	records, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf(`解析 CSV 失败: %v`, err)
	}
	if len(records) < 2 {
		return nil, berrors.ErrInvalidInput
	}
	result := &upstreamdata.ImportResult{Failed: []upstreamdata.ImportFailedRow{}}
	seen := map[string]bool{}
	for i, record := range records[1:] {
		line := i + 2 // 1 起行号且含表头行
		if isEmptyRow(importRow(record)) {
			continue // 空行不计入总数，也不报错
		}
		result.Total++
		node, reason := parseNodeRow(importRow(record))
		if reason != `` {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: reason})
			continue
		}
		if seen[node.Name] {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
				Row: line, Reason: fmt.Sprintf(`节点 %q：文件内名称重复`, node.Name),
			})
			continue
		}
		seen[node.Name] = true
		s.importOneNode(node, result, line)
	}
	logger.Info(`导入后端节点完成`,
		zap.Int(`total`, result.Total), zap.Int(`created`, result.Created),
		zap.Int(`skipped`, result.Skipped), zap.Int(`failed`, len(result.Failed)))
	return result, nil
}

// importOneNode 落库单个节点：同名跳过，其余走与手工新增同一套校验与创建
// 逻辑（创建后即时异步探活也一并继承）；失败只记明细，不中断后续行。
func (s *Service) importOneNode(node *upstreamdata.NodeInput, result *upstreamdata.ImportResult, line int) {
	exists, err := s.NodeCountByName(node.Name)
	if err != nil {
		result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
			Row: line, Reason: fmt.Sprintf(`节点 %q：查询同名节点失败`, node.Name),
		})
		return
	}
	if exists {
		result.Skipped++
		return
	}
	if _, err := s.NodeCreate(node); err != nil {
		result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
			Row: line, Reason: fmt.Sprintf(`节点 %q：%s`, node.Name, nodeImportReason(err)),
		})
		return
	}
	result.Created++
}

// nodeImportReason 把落库错误转成人话（对外失败明细用）。
func nodeImportReason(err error) string {
	switch err {
	case berrors.ErrConflict:
		return `节点名称已存在`
	case berrors.ErrInvalidInput:
		return `名称与地址为必填项`
	}
	return err.Error()
}

// parseNodeRow 解析并校验一行节点（返回入参与非法原因，原因非空即该行失败）。
func parseNodeRow(row importRow) (*upstreamdata.NodeInput, string) {
	name := row.at(0)
	if name == `` {
		return nil, `节点名称为空`
	}
	address := row.at(1)
	if address == `` {
		return nil, fmt.Sprintf(`节点 %q：节点地址为空`, name)
	}
	port := atoiDefault(row.at(2))
	if port < 0 || port > 65535 {
		return nil, fmt.Sprintf(`节点 %q：端口超出范围（1-65535）`, name)
	}
	status := strings.ToLower(row.at(3))
	if !transferStatus[status] {
		return nil, fmt.Sprintf(`节点 %q：状态 %q 非法（enabled/disabled）`, name, status)
	}
	return &upstreamdata.NodeInput{
		Name: name, Address: address, Port: port,
		Status: firstNonEmpty(status, `enabled`),
		Remark: row.at(4), AppIdent: row.at(5),
	}, ``
}
