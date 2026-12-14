// node_transfer.go 后端节点批量导入 / 导出（CSV）。
//
// 与上游导入导出（transfer.go）同一份格式口径：CSV 每行一个节点，
// 扁平布局，列为「节点字段 + 来源应用」——节点是全局基础资源，
// 没有上游那样的分组层级，因此不需要组字段沿用规则。
//
// 导出只含人工维护的字段：绑定上游数是绑定关系统计、在线状态由探活维护，
// 两者都属于自动检测/派生值，不进导入导出字段，导出文件因此可原样回灌
// （导出即备份），也不会把某次探测结果当成事实写回库。
//
// 导入语义：按「节点名称」upsert 回灌——文件里有、库里没有的新建；同名已
// 存在则用文件里的内容覆盖（保持 uuid 与既有绑定不变，等价于按备份恢复）；
// 同一次导入的实例重命名会被识别为日志噪音。单行非法只记失败明细（附 CSV
// 行号与原因），不阻断其他行。
package upstream

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// nodeTransferHeaders 节点 CSV 列定义（导出表头与导入模板一致；列顺序即解析顺序）。
// 仅含人工维护字段：自动检测/派生值（在线状态、绑定上游数）不入表。
var nodeTransferHeaders = []string{
	`节点名称`, `节点协议`, `节点地址`, `端口`, `状态`, `备注`, `来源应用`,
}

// NodeExportRows 导出全部后端节点为 CSV 行（首行为表头，节点按 id 升序）。
func (s *Service) NodeExportRows() ([][]string, error) {
	rows, _, err := s.Nodes(&upstreamdata.NodeQueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	out := make([][]string, 0, len(rows)+1)
	out = append(out, nodeTransferHeaders)
	for _, node := range rows {
		out = append(out, []string{
			node.Name, string(node.Protocol.Normalize()), node.Address, strconv.Itoa(node.Port),
			string(node.Status), node.Remark, node.AppIdent,
		})
	}
	logger.Info(`导出后端节点`, zap.Int(`total`, len(rows)))
	return out, nil
}

// NodeImportTemplateRows 节点导入模板（表头 + 示例行，说明填写规则）。
func NodeImportTemplateRows() [][]string {
	return [][]string{
		nodeTransferHeaders,
		{`node1`, `http`, `10.0.0.1`, `8080`, `enabled`, `示例：状态可填 enabled/disabled`, ``},
		{`node2`, `https`, `10.0.0.2`, `8443`, ``, `示例：协议留空默认 http`, ``},
	}
}

// normalizeNodeTransferRecords 兼容旧版无协议列的节点 CSV：在地址列前补 http。
func normalizeNodeTransferRecords(records [][]string) [][]string {
	if len(records) == 0 {
		return records
	}
	header := importRow(records[0])
	if strings.Compare(header.at(1), `节点协议`) == 0 || strings.Compare(header.at(1), `节点地址`) != 0 {
		return records
	}
	out := [][]string{append([]string(nil), nodeTransferHeaders...)}
	for _, record := range records[1:] {
		row := importRow(record)
		out = append(out, []string{
			row.at(0), string(upstreamdata.NodeProtocolHTTP),
			row.at(1), row.at(2), row.at(3), row.at(4), row.at(5),
		})
	}
	return out
}

// NodeImport 解析 CSV 并批量回灌后端节点，返回导入统计。
func (s *Service) NodeImport(r io.Reader) (*upstreamdata.ImportResult, error) {
	records, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf(`解析 CSV 失败: %v`, err)
	}
	if len(records) < 2 {
		return nil, berrors.ErrInvalidInput
	}
	records = normalizeNodeTransferRecords(records)
	result := &upstreamdata.ImportResult{Failed: []upstreamdata.ImportFailedRow{}}
	seen := map[string]int{} // 名称 → 首次出现的 CSV 行号
	// 同一节点可能被文件里改名后重复出现：行内 Name 会随上次导入改写，
	// 这里按「节点 UUID → 文件中的名称」兜底识别重复，避免把改名误判成新建。
	uuidNames := map[string]string{}
	for i, record := range records[1:] {
		line := i + 2 // 1 起行号且含表头行
		row := importRow(record)
		if isEmptyRow(row) {
			continue // 空行不计入总数，也不报错
		}
		result.Total++
		node, reason := parseNodeRow(row)
		if strings.Compare(reason, ``) != 0 {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: reason})
			continue
		}
		if node == nil {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{Row: line, Reason: `节点解析结果为空`})
			continue
		}
		if first, ok := seen[node.Name]; ok {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
				Row: line, Reason: fmt.Sprintf(`第 %d 行已导入过节点 %q：文件内重复`, first, node.Name),
			})
			continue
		}
		if name, ok := uuidNames[node.Uuid]; ok && strings.Compare(name, node.Name) != 0 {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
				Row: line, Reason: fmt.Sprintf(`第 %d 行已导入过同一节点（原名称 %q）：文件内重复`, seen[name], name),
			})
			continue
		}
		seen[node.Name] = line
		s.importOneNode(node, result, line)
		if strings.Compare(node.Uuid, ``) != 0 {
			uuidNames[node.Uuid] = node.Name
		}
	}
	logger.Info(`导入后端节点完成`,
		zap.Int(`total`, result.Total), zap.Int(`created`, result.Created),
		zap.Int(`updated`, result.Updated), zap.Int(`failed`, len(result.Failed)))
	return result, nil
}

// importOneNode 落库单个节点：按名称 upsert（同名覆盖、不存在新建），
// 失败只记明细，不中断后续行。
func (s *Service) importOneNode(node *upstreamdata.NodeInput, result *upstreamdata.ImportResult, line int) {
	existing, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Name: &node.Name})
	switch {
	case err == nil:
		// 同名已存在：用文件内容覆盖（uuid 不变，既有上游绑定随之外扩生效）
		if err := s.NodeUpdate(existing.Uuid, node); err != nil {
			result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
				Row: line, Reason: fmt.Sprintf(`节点 %q：%s`, node.Name, nodeImportReason(err)),
			})
			return
		}
		node.Uuid = existing.Uuid
		result.Updated++
		return
	case errors.Is(err, berrors.ErrNotFound):
		// 库里没有：新建
	default:
		result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
			Row: line, Reason: fmt.Sprintf(`节点 %q：查询同名节点失败`, node.Name),
		})
		return
	}
	uuid, err := s.NodeCreate(node)
	if err != nil {
		result.Failed = append(result.Failed, upstreamdata.ImportFailedRow{
			Row: line, Reason: fmt.Sprintf(`节点 %q：%s`, node.Name, nodeImportReason(err)),
		})
		return
	}
	node.Uuid = uuid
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
	if strings.Compare(name, ``) == 0 {
		return nil, `节点名称为空`
	}
	protocol := upstreamdata.NodeProtocol(strings.ToLower(row.at(1))).Normalize()
	if !protocol.Valid() {
		return nil, fmt.Sprintf(`节点 %q：协议 %q 不支持（http/https/grpc/tcp）`, name, row.at(1))
	}
	address := row.at(2)
	if strings.Compare(address, ``) == 0 {
		return nil, fmt.Sprintf(`节点 %q：节点地址为空`, name)
	}
	port := atoiDefault(row.at(3))
	if port < 0 || port > 65535 {
		return nil, fmt.Sprintf(`节点 %q：端口超出范围（1-65535）`, name)
	}
	status := strings.ToLower(row.at(4))
	if !transferStatus[status] {
		return nil, fmt.Sprintf(`节点 %q：状态 %q 非法（enabled/disabled）`, name, status)
	}
	return &upstreamdata.NodeInput{
		Name: name, Protocol: protocol, Address: address, Port: port,
		Status: enum.Status(firstNonEmpty(status, `enabled`)),
		Remark: row.at(5), AppIdent: row.at(6),
	}, ``
}
