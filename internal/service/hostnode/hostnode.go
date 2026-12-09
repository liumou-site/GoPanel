// Package hostnode 主机节点业务编排（不含 HTTP 语义）。
//
// 迁移自 backend/service/hostnode_service.go：
// 覆盖节点 CRUD、agent 在线探测（/api/agent/status）、配置推送（/api/agent/config）。
//
// 凭据约定（ISSUE #213）：
//   - 入参走 CreateInput / UpdateInput，出参走 hostnodedata.View（不含 Token）；
//   - 令牌由主节点签发（Create / ResetToken），落库前经 internal/secret 加密
//     （ContextHostNodeToken），库中无明文，明文只在签发响应里出现一次。
package hostnode

import (
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/repository/hostnode"
	nodetunnelsvc "cnb.cool/liumou178/GoPanel/internal/service/nodetunnel"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// Service 主机节点服务。
type Service struct {
	repo *hostnode.Repo // 主机节点仓储

	// tunnels 反向隧道注册表（子节点主动连接主节点建立的通道；nil 表示未启用）。
	// 有隧道时探测/采样/推送优先走隧道，无隧道回退主动拨号（历史部署兼容）。
	tunnels *nodetunnelsvc.Registry

	// purgeMu / lastPurge 历史样本清理节流：清理是全表范围的条件删除，
	// 没必要每轮采样（60 秒）都跑一次，按 purgeInterval 节流即可。
	purgeMu   sync.Mutex
	lastPurge time.Time
}

// SetTunnels 注入反向隧道注册表（server 装配时调用；nil 恢复直连模式）。
func (s *Service) SetTunnels(t *nodetunnelsvc.Registry) { s.tunnels = t }

// purgeInterval 历史样本清理的最小间隔。
const purgeInterval = time.Hour

// New 创建主机节点服务。
func New() *Service {
	return &Service{repo: hostnode.New()}
}

// List 分页查询节点（出参为不含令牌的视图）。
func (s *Service) List(query *hostnodedata.QueryRequest) ([]*hostnodedata.View, int64, error) {
	rows, total, err := s.repo.List(query)
	if err != nil {
		return nil, 0, err
	}
	return hostnodedata.NewViews(rows), total, nil
}

// HasManaged 是否存在受管节点（本机之外至少接入了一台）。
// 通知中心据此决定是否显示节点标签：单机部署下所有消息都来自本机，标签是噪音。
func (s *Service) HasManaged() bool {
	total, err := s.repo.Count(&hostnodedata.QueryRequest{})
	if err != nil || total <= 0 {
		return false
	}
	return true
}

// Get 查询单个节点视图（不含令牌）。
func (s *Service) Get(uuid string) (*hostnodedata.View, error) {
	m, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	return hostnodedata.NewView(m), nil
}

// loadEntity 取实体（含令牌密文，仅内部使用：探测/推送/编辑回填）。
func (s *Service) loadEntity(uuid string) (*hostnodedata.HostNode, error) {
	return s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
}

// Access 节点的接入信息（地址 + 解密后的专属 API Key 明文）。
//
// 仅供服务间调用（资源反代网关）。刻意不放进 model 包：Key 明文一旦进入
// 可序列化结构体，就有被误写进响应的风险。
type Access struct {
	Address string // 形如 http://10.0.0.2:12395
	ApiKey  string // 节点专属 API Key 明文（内嵌节点 UUID）
}

// Access 按 uuid 取节点接入信息。
func (s *Service) Access(uuid string) (*Access, error) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	apiKey, err := DecryptAPIKey(node.ApiKey)
	if err != nil {
		return nil, err
	}
	if strings.Compare(apiKey, ``) == 0 {
		return nil, berrors.ErrInvalidInput
	}
	return &Access{Address: node.Address, ApiKey: apiKey}, nil
}

// Update 编辑节点（名称/地址/备注）。
//
// 只更新这三列：凭据列（api_key）永不参与编辑，也不存在手动重置/删除入口——
// Key 只能随节点删除而失效，避免误操作让线上节点集体失联。
func (s *Service) Update(uuid string, in *hostnodedata.UpdateInput) error {
	m := &hostnodedata.HostNode{Name: in.Name, Address: in.Address, Remark: in.Remark}
	m.ApplyDefaults()
	return s.repo.UpdateFields(uuid, map[string]interface{}{
		`name`:    m.Name,
		`address`: m.Address,
		`remark`:  m.Remark,
	})
}

// Delete 删除节点（一并清理该节点的历史样本）。
//
// 先读一次实体：删掉之后名字就查不到了，日志里只剩一个 UUID，
// 事后无法把这次删除对上「列表里的哪一台」。
func (s *Service) Delete(uuid string) error {
	old, err := s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
	if err != nil {
		return err
	}
	if err := s.repo.Delete(&hostnodedata.QueryRequest{Uuid: &uuid}); err != nil {
		return err
	}
	// 一并清掉该节点的历史样本：节点已不在，残留样本只会让后续复用的
	// UUID（同名重建不会复用 uuid，但手工导库可能）出现幽灵曲线
	if removed, err := s.repo.DeleteMetricsByNode(uuid); err != nil {
		logger.Warn(`删除节点后清理历史样本失败`,
			zap.String(`node_uuid`, uuid), zap.Int64(`removed`, removed), zap.Error(err))
	}
	// 同步删除指向该节点的接入申请：API Key 随节点记录一并失效，申请记录
	// 不再保留（Key 不可复用的落点之一）。
	if err := s.repo.DeleteAppliesByNode(uuid); err != nil {
		logger.Warn(`删除节点后清理接入申请失败`,
			zap.String(`node_uuid`, uuid), zap.Error(err))
	}
	logger.Info(`删除主机节点`,
		zap.String(`node_uuid`, uuid),
		zap.String(`node_name`, old.Name),
		zap.String(`address`, old.Address))
	return nil
}

// Check 按 uuid 探测节点状态（在线监控；令牌在服务内解密）。
// 返回探测后的真实状态：online / offline。
func (s *Service) Check(uuid string) (string, error) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return ``, err
	}
	status, _, err := s.checkEntity(node)
	return status, err
}

// CheckEntity 探测指定实体（服务内部/周期任务使用，入参已含令牌密文）。
func (s *Service) CheckEntity(node *hostnodedata.HostNode) (string, error) {
	status, _, err := s.checkEntity(node)
	return status, err
}

// CheckAll 探测全部节点状态（监控周期任务调用；数据库未就绪时跳过）。
func (s *Service) CheckAll() {
	if s.repo.Ready() != nil {
		return
	}
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		logger.Error(`节点巡检失败：读取节点列表出错`, zap.Error(err))
		return
	}
	for _, node := range nodes {
		s.probeAndLog(node)
	}
}

// probeAndLog 探测单个节点，并按「状态是否变化」决定是否输出日志。
//
// 降噪口径：节点长期离线时每 60 秒刷一行会被日志淹没（行数 = 轮数 × 节点数），
// 因此状态未变化一律静默；一旦翻转（在线→离线 / 离线→在线）必记一行并带上原因，
// 离线这一类还给出具体失败原因（连接被拒 / 超时 / HTTP 401 等）。
// 本机侧错误（令牌解密失败、状态回写失败）不属于抖动，每次都要记——那是必须
// 人工介入的配置问题，且不会自己恢复。
func (s *Service) probeAndLog(node *hostnodedata.HostNode) {
	status, reason, err := s.checkEntity(node)
	fields := []zap.Field{
		zap.String(`node_uuid`, node.Uuid),
		zap.String(`node_name`, node.Name),
		zap.String(`address`, node.Address),
	}
	if err != nil {
		logger.Error(`节点巡检失败：本机侧错误`, append(fields, zap.Error(err))...)
		return
	}
	if strings.Compare(status, node.Status) == 0 {
		return
	}
	fields = append(fields, zap.String(`from`, node.Status), zap.String(`to`, status))
	if strings.Compare(status, hostnodedata.StatusOffline) == 0 {
		logger.Warn(`节点转为离线`, append(fields, zap.String(`reason`, reason))...)
		// 站内通知与日志同源：只在状态翻转时推一次，持续离线不刷屏
		notifyNodeStatus(node, status, reason)
		return
	}
	logger.Info(`节点转为在线`, fields...)
	notifyNodeStatus(node, status, ``)
}

// markStatus 回写节点状态与最近探测时间。
func (s *Service) markStatus(node *hostnodedata.HostNode, update hostnodedata.StatusUpdate) error {
	update.Uuid = node.Uuid
	update.LastCheckAt = util.ToUint(time.Now().Unix())
	return s.repo.UpdateStatus(&update)
}

var monitorOnce sync.Once

// StartMonitor 启动节点状态监控与性能采样周期任务（60 秒一轮，单例）。
//
// 一轮里先探测后采样，顺序不能反：采样只对「本轮探到在线」的节点执行，
// 否则离线节点会白白等满一次超时，并把全 0 的样本写进历史曲线。
func (s *Service) StartMonitor() {
	monitorOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(hostnodedata.MetricIntervalSec * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				s.CheckAll()
				s.SampleAll()
			}
		}()
	})
}
