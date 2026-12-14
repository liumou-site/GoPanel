// transfer.go 上游批量导入 / 导出（CSV）。
//
// CSV 采用「每行一个节点绑定」的扁平布局：前 8 列为上游组字段（每组首行
// 必填，后续行留空沿用上一组），中间 7 列为节点绑定字段（节点协议/名称/地址
// 引用或创建，权重与备用节点在绑定上配置），末列为上游组负载均衡策略。
// UTF-8 BOM 由 handler 写出侧负责（Excel 识别中文表头）；本文件只处理 UTF-8 文本。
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

	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
)

// CSV 列定义（导出表头与导入模板一致；列顺序即解析顺序）。
var transferHeaders = []string{
	`上游名称`, `默认权重`, `最大失败次数`, `失败超时(秒)`,
	`健康检查`, `健康检查路径`, `状态`, `备注`,
	`节点名称`, `节点协议`, `节点地址`, `端口`, `绑定权重`, `备用节点`, `节点状态`,
	`负载均衡`,
}

// 协议与开关字段的合法取值。
var (
	transferOnOff       = map[string]bool{`on`: true, `off`: true, ``: true}
	transferStatus      = map[string]bool{`enabled`: true, `disabled`: true, ``: true}
	transferLoadBalance = map[string]bool{
		`round_robin`: true, `ip_hash`: true, `least_conn`: true, `random`: true, ``: true,
	}
)

// ExportRows 导出全部上游及其节点绑定为 CSV 行（首行为表头）。
func (s *Service) ExportRows() ([][]string, error) {
	rows, _, err := s.List(&upstreamdata.QueryRequest{Size: -1})
	if err != nil {
		return nil, err
	}
	// 节点视图一次批装（绑定 + 节点两条 SQL），避免逐行 Get 造成 N+1
	uuids := make([]string, 0, len(rows))
	for _, item := range rows {
		uuids = append(uuids, item.Uuid)
	}
	views, err := s.NodeViewsBatch(uuids)
	if err != nil {
		return nil, err
	}
	out := [][]string{transferHeaders}
	for _, item := range rows {
		nodes := views[item.Uuid]
		for i := range nodes {
			node := nodes[i]
			// 组字段仅写在每组首行；后续行留空，导入时沿用上一组
			group := []string{"", "", "", "", "", "", "", ""}
			if i == 0 {
				group = []string{
					item.Name,
					strconv.Itoa(item.Weight), strconv.Itoa(item.MaxFails),
					strconv.Itoa(item.FailTimeout), string(item.HealthCheck),
					item.HealthPath, string(item.Status), item.Remark,
				}
			}
			// 负载均衡是组级字段，放在行末；后续节点行留空
			lb := ``
			if i == 0 {
				lb = string(item.LoadBalance.Normalize())
			}
			out = append(out, append(group,
				node.Name, string(node.Protocol.Normalize()), node.Address, strconv.Itoa(node.Port),
				strconv.Itoa(node.Weight), string(node.Backup), string(node.Status), lb,
			))
		}
		// 无节点的上游也导出一行（节点列留空），保证导出/导入行数守恒
		if len(nodes) == 0 {
			out = append(out, []string{
				item.Name,
				strconv.Itoa(item.Weight), strconv.Itoa(item.MaxFails),
				strconv.Itoa(item.FailTimeout), string(item.HealthCheck),
				item.HealthPath, string(item.Status), item.Remark,
				``, ``, ``, ``, ``, ``, ``, string(item.LoadBalance.Normalize()),
			})
		}
	}
	return out, nil
}

// normalizeTransferRecords 兼容旧版「组级协议」CSV：
// 旧表头第 2 列为「协议」，节点段没有协议列；导入前把组协议下沉到每个节点，
// 后续节点行沿用上一组协议。新格式（节点协议列）原样返回。
func normalizeTransferRecords(records [][]string) [][]string {
	if len(records) == 0 {
		return records
	}
	header := importRow(records[0])
	if strings.Compare(header.at(1), `协议`) != 0 {
		return records
	}
	out := [][]string{append([]string(nil), transferHeaders...)}
	currentProtocol := string(upstreamdata.NodeProtocolHTTP)
	for _, record := range records[1:] {
		row := importRow(record)
		if isEmptyRow(row) {
			out = append(out, record)
			continue
		}
		if name := row.at(0); strings.Compare(name, ``) != 0 {
			currentProtocol = strings.ToLower(row.at(1))
			if strings.Compare(currentProtocol, ``) == 0 {
				currentProtocol = string(upstreamdata.NodeProtocolHTTP)
			}
		}
		out = append(out, []string{
			row.at(0), row.at(2), row.at(3), row.at(4), row.at(5),
			row.at(6), row.at(7), row.at(8),
			row.at(9), currentProtocol, row.at(10), row.at(11),
			row.at(12), row.at(13), row.at(14), row.at(15),
		})
	}
	return out
}

// ImportTemplateRows 导入模板（表头 + 示例行，说明填写规则）。
func ImportTemplateRows() [][]string {
	return [][]string{
		transferHeaders,
		{`web`, `1`, `3`, `10`, `off`, `/`, `enabled`, `示例：每组首行填上游字段`,
			`node1`, `http`, `10.0.0.1`, `8080`, `1`, `off`, `enabled`, `round_robin`},
		{``, ``, ``, ``, ``, ``, ``, `示例：后续行组字段留空=沿用上一组`,
			`node2`, `http`, `10.0.0.2`, `8080`, `2`, `off`, `enabled`, ``},
	}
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
	records = normalizeTransferRecords(records)
	inputs, result := parseImportRecords(records[1:])
	for _, in := range inputs {
		if err := s.importGroup(in); err != nil {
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
func (s *Service) importGroup(in *importInput) error {
	bindings := make([]upstreamdata.NodeBindInput, 0, len(in.Nodes))
	for _, node := range in.Nodes {
		nodeUuid, _, err := s.EnsureNode(&upstreamdata.EnsureNodeParams{
			Name: node.Name, Protocol: upstreamdata.NodeProtocol(node.Protocol),
			Address: node.Address, Port: node.Port,
			Remark: `上游导入创建`, Status: node.Status,
		})
		if err != nil {
			return fmt.Errorf(`节点 %s:%d 创建失败: %v`, node.Address, node.Port, err)
		}
		bindings = append(bindings, upstreamdata.NodeBindInput{
			NodeUuid: nodeUuid, Weight: node.Weight, Backup: node.Backup,
		})
	}
	_, err := s.Create(&upstreamdata.SaveInput{
		Name:        in.Name,
		Weight:      in.Weight,
		MaxFails:    in.MaxFails,
		FailTimeout: in.FailTimeout,
		HealthCheck: in.HealthCheck,
		HealthPath:  in.HealthPath,
		Status:      in.Status,
		Remark:      in.Remark,
		LoadBalance: in.LoadBalance,
		Bindings:    bindings,
	})
	return err
}
