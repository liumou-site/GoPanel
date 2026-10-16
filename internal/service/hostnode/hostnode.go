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
	"sync"
	"time"

	"go.uber.org/zap"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/repository/hostnode"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// Service 主机节点服务。
type Service struct {
	repo *hostnode.Repo // 主机节点仓储

	// purgeMu / lastPurge 历史样本清理节流：清理是全表范围的条件删除，
	// 没必要每轮采样（60 秒）都跑一次，按 purgeInterval 节流即可。
	purgeMu   sync.Mutex
	lastPurge time.Time
}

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

// Access 节点的接入信息（地址 + 解密后的令牌明文）。
//
// 仅供服务间调用（资源反代网关）。刻意不放进 model 包：令牌明文一旦进入
// 可序列化结构体，就有被误写进响应的风险。
type Access struct {
	Address string // 形如 http://10.0.0.2:12395
	Token   string // 节点接入令牌明文
}

// Access 按 uuid 取节点接入信息。
func (s *Service) Access(uuid string) (*Access, error) {
	node, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	token, err := DecryptToken(node.Token)
	if err != nil {
		return nil, err
	}
	if token == `` {
		return nil, berrors.ErrInvalidInput
	}
	return &Access{Address: node.Address, Token: token}, nil
}

// Create 新增节点（名称唯一性校验；令牌由主节点签发并加密落库）。
//
// 第二个返回值是令牌明文，**只在本次响应里下发一次**；调用方必须把它
// 展示给用户去子节点粘贴，之后主节点无法再次还原。
func (s *Service) Create(in *hostnodedata.CreateInput) (*hostnodedata.CreateResult, error) {
	if in.Name == `` || in.Address == `` {
		return nil, berrors.ErrInvalidInput
	}
	exists, err := s.repo.Count(&hostnodedata.QueryRequest{Name: &in.Name})
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, berrors.ErrConflict
	}
	plain := newToken()
	if plain == `` {
		return nil, berrors.ErrInvalidInput
	}
	token, err := EncryptToken(plain)
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.HostNode{Name: in.Name, Address: in.Address, Token: token, Remark: in.Remark}
	m.ApplyDefaults()
	if err := s.repo.Create(m); err != nil {
		return nil, err
	}
	// 签发令牌是「让一台机器开始受本面板管理」的起点，留痕便于事后回答
	// 「这台是什么时候被加进来的」。**不记令牌明文**。
	logger.Info(`新增主机节点并签发接入令牌`,
		zap.String(`node_uuid`, m.Uuid),
		zap.String(`node_name`, m.Name),
		zap.String(`address`, m.Address))
	return &hostnodedata.CreateResult{Uuid: m.Uuid, Token: plain}, nil
}

// Update 编辑节点（名称/地址/备注；令牌不在此处变更）。
func (s *Service) Update(uuid string, in *hostnodedata.UpdateInput) error {
	old, err := s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
	if err != nil {
		return err
	}
	m := &hostnodedata.HostNode{Id: old.Id, Uuid: uuid, Name: in.Name, Address: in.Address, Token: old.Token, Remark: in.Remark}
	m.ApplyDefaults()
	return s.repo.Update(m)
}

// ResetToken 重新签发节点令牌并返回明文（同样只返回一次）。
//
// 重置后子节点旧令牌立即失效，需到子节点「本机接入」处重新粘贴。
func (s *Service) ResetToken(uuid string) (string, error) {
	old, err := s.repo.GetBy(&hostnodedata.QueryRequest{Uuid: &uuid})
	if err != nil {
		return ``, err
	}
	plain := newToken()
	if plain == `` {
		return ``, berrors.ErrInvalidInput
	}
	token, err := EncryptToken(plain)
	if err != nil {
		return ``, err
	}
	old.Token = token
	if err := s.repo.Update(old); err != nil {
		return ``, err
	}
	// 重置会让子节点上的旧令牌立即失效（表现为该节点探测转离线、资源页报
	// 「节点不可达」），是「存量功能被主动打断」的操作，必须留痕以便对上
	// 「某台机器是什么时候开始连不上的」。**不记令牌明文**。
	logger.Info(`重置主机节点接入令牌`,
		zap.String(`node_uuid`, uuid),
		zap.String(`node_name`, old.Name),
		zap.String(`address`, old.Address))
	return plain, nil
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
	if status == node.Status {
		return
	}
	fields = append(fields, zap.String(`from`, node.Status), zap.String(`to`, status))
	if status == hostnodedata.StatusOffline {
		logger.Warn(`节点转为离线`, append(fields, zap.String(`reason`, reason))...)
		return
	}
	logger.Info(`节点转为在线`, fields...)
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
