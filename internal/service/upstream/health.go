// health.go 上游健康检测：TCP 拨测 + 可选 HTTP 健康路径探测。
//
// 结果（逐节点与整体在线状态、检测时间）落库，供列表展示与筛选；
// 支持单组检测（行内按钮）、全量检测（工具栏按钮）与后台周期检测
// （面板启动即开始，不间断巡检启用状态的上游）。
//
// 探测语义：
//   - 所有协议先做 TCP 拨测（拨不通即离线）；
//   - http/https 且上游 HealthCheck=on 时，再对 HealthPath 发 HTTP 请求
//     （状态码 < 400 视为在线；证书校验跳过——后端多为自签名，探活不是安全边界）；
//   - tcp/grpc 协议与 HealthCheck=off 的上游只做 TCP 拨测；
//   - 地址为空 / unix: / 变量形式的 dial 无法探测，保留原状态不动。
package upstream

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/enum"
	upstreamdata "cnb.cool/liumou178/GoPanel/internal/model/upstream"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// enabledStatus 启用状态取值（与模型 Status 字段约定一致）
const enabledStatus = `enabled`

// defaultFailTimeout 单节点独立检测时的探测超时（秒，与组默认值一致）
const defaultFailTimeout = 10

// 探测参数
const (
	// probeTimeoutCap 单节点探测超时上限：手动检测要即时反馈，不能等满 FailTimeout
	probeTimeoutCap = 5 * time.Second
	// probeTimeoutFloor 探测超时下限
	probeTimeoutFloor = time.Second
	// sweepWorkers 全量检测的并发上限（按上游组并行）
	sweepWorkers = 8
)

// NodeCheckResult 单节点检测结果（Online 为空表示未探测、保留原状态）。
type NodeCheckResult struct {
	NodeUuid string      `json:"node_uuid"`       // 节点UUID
	Name     string      `json:"name"`            // 节点名称
	Dial     string      `json:"dial"`            // 探测地址
	Online   enum.Online `json:"online"`          // on/off（空=跳过未探测）
	Latency  int         `json:"latency"`         // 耗时（毫秒，失败为 0）
	Error    string      `json:"error,omitempty"` // 失败/跳过原因
}

// UpstreamCheckResult 单上游检测结果。
type UpstreamCheckResult struct {
	UpstreamUuid string            `json:"upstream_uuid"` // 上游UUID
	Name         string            `json:"name"`          // 上游名称
	Online       enum.Online       `json:"online"`        // 整体在线状态
	Nodes        []NodeCheckResult `json:"nodes"`         // 逐节点结果
}

// HealthSummary 全量检测汇总。
type HealthSummary struct {
	Total   int `json:"total"`   // 检测的上游组数
	Online  int `json:"online"`  // 在线组数
	Offline int `json:"offline"` // 离线组数
}

// probeNode 探测单个节点（纯函数，并发安全）。返回值的 Online 为空表示跳过。
// 探测超时取上游组 FailTimeout（节点资源不配置失败参数）。
func probeNode(up *upstreamdata.Upstream, node *upstreamdata.Node) NodeCheckResult {
	result := NodeCheckResult{NodeUuid: node.Uuid, Name: node.Name, Dial: node.Dial()}
	dial := strings.TrimSpace(node.Dial())
	if strings.Compare(dial, ``) == 0 {
		result.Error = `地址为空`
		return result
	}
	if strings.HasPrefix(dial, `unix:`) || strings.HasPrefix(dial, `$`) {
		result.Error = `该地址形式暂不支持探测`
		return result
	}
	timeout := probeTimeout(up.FailTimeout)
	if node.Protocol.IsHTTP() && up.HealthCheck.IsOn() {
		return probeHTTP(up, node, dial, result)
	}
	start := time.Now()
	conn, err := net.DialTimeout(`tcp`, dial, timeout)
	if err != nil {
		result.Error = shortErr(err)
		return result
	}
	_ = conn.Close()
	result.Online = enum.OnlineOn
	result.Latency = int(time.Since(start).Milliseconds())
	return result
}

// probeHTTP 拨通 TCP 后按健康路径发 HTTP 请求（后端节点为 http/https 且组开启健康检查时）。
func probeHTTP(up *upstreamdata.Upstream, node *upstreamdata.Node, dial string, result NodeCheckResult) NodeCheckResult {
	timeout := probeTimeout(up.FailTimeout)
	scheme := string(upstreamdata.NodeProtocolHTTP)
	if node.Protocol.Normalize() == upstreamdata.NodeProtocolHTTPS {
		scheme = string(upstreamdata.NodeProtocolHTTPS)
	}
	path := strings.TrimSpace(up.HealthPath)
	if strings.Compare(path, ``) == 0 {
		path = `/`
	}
	if !strings.HasPrefix(path, `/`) {
		path = `/` + path
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // #nosec G402 -- 后端多为自签名证书，探活不是安全边界
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+`://`+dial+path, nil)
	if err != nil {
		result.Error = shortErr(err)
		return result
	}
	req.Header.Set(`User-Agent`, `GoPanel-HealthCheck/1.0`)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		result.Error = shortErr(err)
		return result
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusBadRequest {
		result.Error = `HTTP ` + strconv.Itoa(resp.StatusCode)
		return result
	}
	result.Online = enum.OnlineOn
	result.Latency = int(time.Since(start).Milliseconds())
	return result
}

// probeTimeout 探测超时：节点 FailTimeout 截断到 [1s, 5s]
func probeTimeout(failTimeout int) time.Duration {
	if failTimeout <= 0 {
		return probeTimeoutCap
	}
	d := time.Duration(failTimeout) * time.Second
	if d > probeTimeoutCap {
		return probeTimeoutCap
	}
	if d < probeTimeoutFloor {
		return probeTimeoutFloor
	}
	return d
}

// shortErr 压缩探测错误信息（超时等错误原文较长，展示层只留要点）
func shortErr(err error) string {
	msg := err.Error()
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}

// CheckUpstream 检测单个上游：并发探测全部启用节点并落库（跳过的节点保留原状态），
// 整体在线 = 任一启用节点在线。
func (s *Service) CheckUpstream(uuid string) (*UpstreamCheckResult, error) {
	up, err := s.up.GetBy(&upstreamdata.QueryRequest{Uuid: uuid})
	if err != nil {
		return nil, err
	}
	nodes, err := s.enabledNodes(uuid)
	if err != nil {
		return nil, err
	}
	return s.checkUpstreamNodes(up, nodes), nil
}

// CheckNode 检测单个节点资源（节点管理页行内按钮）：TCP 拨测（HTTP 健康路径
// 依赖上游组配置，单节点检测不携带），结果落库到节点自身。
func (s *Service) CheckNode(uuid string) (*NodeCheckResult, error) {
	node, err := s.node.GetBy(&upstreamdata.NodeQueryRequest{Uuid: uuid})
	if err != nil {
		return nil, err
	}
	probe := &upstreamdata.Upstream{FailTimeout: defaultFailTimeout}
	result := probeNode(probe, node)
	if len(result.Online) != 0 {
		_ = s.node.UpdateStatus(node.Uuid, result.Online, util.ToUint(time.Now().Unix()))
	}
	return &result, nil
}

// enabledNodes 取上游绑定的全部启用节点（探活与转发同口径，按绑定顺序）。
func (s *Service) enabledNodes(upstreamUuid string) ([]*upstreamdata.Node, error) {
	bindMap, err := s.bind.ListByUpstreamUuids([]string{upstreamUuid})
	if err != nil {
		return nil, err
	}
	nodeUuids := make([]string, 0, len(bindMap[upstreamUuid]))
	for _, b := range bindMap[upstreamUuid] {
		nodeUuids = append(nodeUuids, b.NodeUuid)
	}
	nodeMap, err := s.node.ListByUuids(nodeUuids)
	if err != nil {
		return nil, err
	}
	nodes := make([]*upstreamdata.Node, 0, len(nodeUuids))
	for _, b := range bindMap[upstreamUuid] {
		if node, ok := nodeMap[b.NodeUuid]; ok && node.Status.IsEnabled() {
			nodes = append(nodes, node)
		}
	}
	return nodes, nil
}

// checkUpstreamNodes 并发探测并落库（CheckUpstream 与全量检测共用）。
func (s *Service) checkUpstreamNodes(up *upstreamdata.Upstream, nodes []*upstreamdata.Node) *UpstreamCheckResult {
	result := &UpstreamCheckResult{UpstreamUuid: up.Uuid, Name: up.Name, Online: `off`}
	now := util.ToUint(time.Now().Unix())
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, node := range nodes {
		if !node.Status.IsEnabled() {
			continue // 禁用节点不参与转发，也不参与探测与聚合
		}
		wg.Add(1)
		go func(node *upstreamdata.Node) {
			defer wg.Done()
			check := probeNode(up, node)
			if len(check.Online) != 0 {
				_ = s.node.UpdateStatus(node.Uuid, check.Online, now)
			}
			mu.Lock()
			defer mu.Unlock()
			result.Nodes = append(result.Nodes, check)
			if check.Online == enum.OnlineOn {
				result.Online = enum.OnlineOn
			}
		}(node)
	}
	wg.Wait()
	_ = s.up.UpdateStatus(up.Uuid, result.Online, now)
	// 状态有变化时发布站内通知（异常 error/warn、恢复 info；持续不变不打扰）
	notifyUpstreamHealth(up, result, nodes)
	return result
}

// CheckAll 全量检测：并发巡检全部启用的上游，返回汇总计数。
func (s *Service) CheckAll() (*HealthSummary, error) {
	status := enabledStatus
	rows, _, err := s.up.List(&upstreamdata.QueryRequest{Status: &status, Size: -1})
	if err != nil {
		return nil, err
	}
	summary := &HealthSummary{Total: len(rows)}
	sem := make(chan struct{}, sweepWorkers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, up := range rows {
		wg.Add(1)
		sem <- struct{}{}
		go func(up *upstreamdata.Upstream) {
			defer func() { <-sem; wg.Done() }()
			nodes, nodeErr := s.enabledNodes(up.Uuid)
			if nodeErr != nil {
				logger.Warn(`上游健康检测读取节点失败`, zap.String(`uuid`, up.Uuid), zap.Error(nodeErr))
				return
			}
			check := s.checkUpstreamNodes(up, nodes)
			mu.Lock()
			defer mu.Unlock()
			if check.Online == enum.OnlineOn {
				summary.Online++
			} else {
				summary.Offline++
			}
		}(up)
	}
	wg.Wait()
	return summary, nil
}
