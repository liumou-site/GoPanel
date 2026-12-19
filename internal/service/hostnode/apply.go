// apply.go 节点接入申请的主节点侧编排：受理申请、审批、下发绑定节点 ID 的 API Key。
//
// 与旧的「主节点签发注册命令」模型相比，主动权在子节点：
//
//	子节点填主节点地址 → POST /api/agent/apply（带本机生成的 request_id + secret）
//	  → 主节点管理员同意/拒绝
//	  → 同意时创建 host_node 并生成 gnk_<节点UUID>_<随机> 的专属 API Key
//	  → 子节点凭 secret 轮询领取（明文只下发一次）
//
// 主节点仍然没有「凭空添加节点」的入口：节点记录只能由一张被批准的申请产生。
package hostnode

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/util"
)

const (
	// applySecretMinLen 申请凭据最小长度（子节点生成的是 64 位十六进制）。
	applySecretMinLen = 16
	// redeliverWindow API Key 重复领取窗口：首次领取后一段时间内再次轮询
	// 仍返回明文，避免「响应丢包 → 节点永远拿不到 Key」的死局。
	redeliverWindow = 5 * time.Minute
)

// Apply 受理一次接入申请（子节点调用，此时还没有任何凭据）。
//
// 幂等：同一 request_id 重复提交只更新自报信息，不新建申请。
func (s *Service) Apply(in *hostnodedata.ApplyInput) (*hostnodedata.ApplyResult, error) {
	if in == nil {
		return nil, berrors.ErrInvalidInput
	}
	// 两级上限：本机已是别人的子节点时不再受理新的加入申请
	if err := checkChildNode(); err != nil {
		logger.Warn(`拒绝接入申请：本机已作为子节点接入上级面板`)
		return nil, err
	}
	requestId := strings.TrimSpace(in.RequestId)
	applySecret := strings.TrimSpace(in.Secret)
	if strings.Compare(requestId, ``) == 0 || len(applySecret) < applySecretMinLen {
		return nil, berrors.ErrInvalidInput
	}
	if existing, err := s.repo.GetApplyByRequestId(requestId); err == nil {
		s.refreshApply(existing, in)
		return &hostnodedata.ApplyResult{Uuid: existing.Uuid, Status: existing.Status}, nil
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	m := &hostnodedata.NodeApply{
		RequestId:  requestId,
		SecretHash: HashApplySecret(applySecret),
		Hostname:   strings.TrimSpace(in.Hostname),
		Address:    strings.TrimSpace(in.Address),
		Version:    strings.TrimSpace(in.Version),
		OS:         strings.TrimSpace(in.OS),
		Arch:       strings.TrimSpace(in.Arch),
		Status:     hostnodedata.ApplyPending,
	}
	if err := s.repo.CreateApply(m); err != nil {
		return nil, err
	}
	// 同地址且同申请凭据只保留最新一张待审批申请：管理员不必面对一列重复条目；
	// 必须按 secret_hash 收窄，不能让陌生申请作废他人的待审批记录（SEC-03）
	if err := s.repo.ReplacePendingByAddress(m.Address, m.SecretHash, m.Uuid); err != nil {
		logger.Warn(`作废同地址旧申请失败`, zap.String(`apply_uuid`, m.Uuid), zap.Error(err))
	}
	logger.Info(`收到节点接入申请`,
		zap.String(`apply_uuid`, m.Uuid),
		zap.String(`hostname`, m.Hostname),
		zap.String(`address`, m.Address),
		zap.String(`version`, m.Version))
	// 只有「新建申请」才通知：重复提交走上面的幂等刷新分支，不再重复提醒
	notifyNodeApply(m)
	return &hostnodedata.ApplyResult{Uuid: m.Uuid, Status: m.Status}, nil
}

// refreshApply 刷新同一张申请的自报信息（重复提交时调用）。
func (s *Service) refreshApply(m *hostnodedata.NodeApply, in *hostnodedata.ApplyInput) {
	m.Hostname = strings.TrimSpace(in.Hostname)
	if address := strings.TrimSpace(in.Address); strings.Compare(address, ``) != 0 {
		m.Address = address
	}
	m.Version = strings.TrimSpace(in.Version)
	m.OS = strings.TrimSpace(in.OS)
	m.Arch = strings.TrimSpace(in.Arch)
	if err := s.repo.UpdateApply(m); err != nil {
		logger.Warn(`刷新接入申请失败`, zap.String(`apply_uuid`, m.Uuid), zap.Error(err))
	}
}

// ApplyState 查询申请状态（子节点凭申请时的 secret 轮询）。
//
// 审批通过后的首次轮询（以及领取后 redeliverWindow 内的重复轮询）返回
// API Key 明文；其余情况只返回状态。
func (s *Service) ApplyState(applyUuid, applySecret string) (*hostnodedata.ApplyStatusView, error) {
	applyUuid = strings.TrimSpace(applyUuid)
	if strings.Compare(applyUuid, ``) == 0 {
		return nil, berrors.ErrInvalidInput
	}
	m, err := s.repo.GetApplyByUuid(applyUuid)
	if err != nil {
		return nil, err
	}
	if !secretMatches(m.SecretHash, applySecret) {
		// 不区分「申请不存在」与「secret 不对」：避免枚举申请 ID
		return nil, berrors.ErrUnauthorized
	}
	view := &hostnodedata.ApplyStatusView{
		Uuid:     m.Uuid,
		Status:   m.Status,
		NodeUuid: m.NodeUuid,
		Remark:   m.Remark,
	}
	if strings.Compare(m.Status, hostnodedata.ApplyApproved) != 0 || strings.Compare(m.NodeUuid, ``) == 0 {
		return view, nil
	}
	node, err := s.loadEntity(m.NodeUuid)
	if err != nil {
		return view, nil
	}
	view.Name = node.Name
	if !s.canDeliver(m) {
		return view, nil
	}
	plain, err := DecryptAPIKey(node.ApiKey)
	if err != nil || strings.Compare(plain, ``) == 0 {
		logger.Error(`领取节点 API Key 失败：密文不可用`,
			zap.String(`node_uuid`, node.Uuid), zap.Error(err))
		return view, nil
	}
	view.ApiKey = plain
	if m.DeliveredAt == 0 {
		m.DeliveredAt = util.ToUint(time.Now().Unix())
		if err := s.repo.UpdateApply(m); err != nil {
			logger.Warn(`记录 API Key 领取时间失败`, zap.String(`apply_uuid`, m.Uuid), zap.Error(err))
		}
	}
	return view, nil
}

// canDeliver 是否允许下发 API Key 明文（首次领取或重复领取窗口内）。
func (s *Service) canDeliver(m *hostnodedata.NodeApply) bool {
	if m.DeliveredAt == 0 {
		return true
	}
	return time.Since(time.Unix(util.ToInt64(m.DeliveredAt), 0)) < redeliverWindow
}

// Applies 分页查询接入申请（主节点管理页）。
func (s *Service) Applies(q *hostnodedata.ApplyQuery) ([]*hostnodedata.ApplyView, int64, error) {
	if q == nil {
		q = &hostnodedata.ApplyQuery{}
	}
	q.Normalize()
	rows, total, err := s.repo.ListApplies(q)
	if err != nil {
		return nil, 0, err
	}
	return hostnodedata.NewApplyViews(rows), total, nil
}

// PendingApplyCount 待审批申请数量（首页统计）。
func (s *Service) PendingApplyCount() int64 {
	total, err := s.repo.CountPendingApplies()
	if err != nil {
		return 0
	}
	return total
}

// Approve 同意接入申请：创建节点并生成与该节点 UUID 绑定的专属 API Key。
//
// 响应里不含凭据明文——Key 只回传给发起申请的那台机器（凭 secret 领取）。
func (s *Service) Approve(applyUuid string) (*hostnodedata.ApproveResult, error) {
	// 两级上限：本机已是别人的子节点时，既不能收新申请，也不能把存量申请批成三级链
	if err := checkChildNode(); err != nil {
		logger.Warn(`拒绝审批接入申请：本机已作为子节点接入上级面板`)
		return nil, err
	}
	m, err := s.repo.GetApplyByUuid(strings.TrimSpace(applyUuid))
	if err != nil {
		return nil, err
	}
	switch m.Status {
	case hostnodedata.ApplyApproved:
		name := ``
		if node, getErr := s.loadEntity(m.NodeUuid); getErr == nil {
			name = node.Name
		}
		return &hostnodedata.ApproveResult{Uuid: m.NodeUuid, Name: name}, nil
	case hostnodedata.ApplyRejected:
		return nil, errors.New(`该申请已被拒绝，请让节点重新发起申请`)
	}
	name, err := s.uniqueNodeName(m.Hostname)
	if err != nil {
		return nil, err
	}
	node := &hostnodedata.HostNode{Name: name, Address: m.Address, Remark: `由接入申请自动创建`}
	node.ApplyDefaults()
	if err := s.repo.Create(node); err != nil {
		return nil, err
	}
	// API Key 内嵌刚生成的节点 UUID：先建节点拿到 UUID，再回写密文
	plain := newAPIKey(node.Uuid)
	cipher, encErr := EncryptAPIKey(plain)
	if strings.Compare(plain, ``) == 0 || encErr != nil {
		_ = s.repo.Delete(&hostnodedata.QueryRequest{Uuid: &node.Uuid})
		if encErr != nil {
			return nil, encErr
		}
		return nil, berrors.ErrInvalidInput
	}
	node.ApiKey = cipher
	if err := s.repo.Update(node); err != nil {
		_ = s.repo.Delete(&hostnodedata.QueryRequest{Uuid: &node.Uuid})
		return nil, err
	}
	m.Status = hostnodedata.ApplyApproved
	m.NodeUuid = node.Uuid
	if err := s.repo.UpdateApply(m); err != nil {
		logger.Warn(`申请状态回写失败`, zap.String(`apply_uuid`, m.Uuid), zap.Error(err))
	}
	logger.Info(`已批准节点接入申请`,
		zap.String(`apply_uuid`, m.Uuid),
		zap.String(`node_uuid`, node.Uuid),
		zap.String(`node_name`, node.Name),
		zap.String(`address`, node.Address))
	go s.probeAfterRegister(node)
	return &hostnodedata.ApproveResult{Uuid: node.Uuid, Name: node.Name}, nil
}

// Reject 拒绝接入申请（备注会回传给申请方展示）。
func (s *Service) Reject(applyUuid, remark string) error {
	m, err := s.repo.GetApplyByUuid(strings.TrimSpace(applyUuid))
	if err != nil {
		return err
	}
	if strings.EqualFold(m.Status, hostnodedata.ApplyApproved) {
		return errors.New(`该申请已批准，如需停止管理请直接删除对应节点`)
	}
	m.Status = hostnodedata.ApplyRejected
	m.Remark = strings.TrimSpace(remark)
	if err := s.repo.UpdateApply(m); err != nil {
		return err
	}
	logger.Info(`已拒绝节点接入申请`,
		zap.String(`apply_uuid`, m.Uuid),
		zap.String(`hostname`, m.Hostname),
		zap.String(`remark`, m.Remark))
	return nil
}

// uniqueNodeName 由节点主机名推导唯一节点名：重名追加 -2 / -3 … 序号。
func (s *Service) uniqueNodeName(hostname string) (string, error) {
	base := strings.TrimSpace(hostname)
	if strings.Compare(base, ``) == 0 {
		base = `node`
	}
	candidate := base
	for i := 2; ; i++ {
		count, err := s.repo.Count(&hostnodedata.QueryRequest{Name: &candidate})
		if err != nil {
			return ``, err
		}
		if count == 0 {
			return candidate, nil
		}
		candidate = fmt.Sprintf(`%s-%d`, base, i)
	}
}

// probeAfterRegister 审批通过后的补探测：异步执行，失败只留 Debug 级日志
// （节点刚通过审批时面板可能还没起来，等下一轮巡检自然会恢复）。
func (s *Service) probeAfterRegister(node *hostnodedata.HostNode) {
	if _, err := s.CheckEntity(node); err != nil {
		logger.Debug(`接入后补探测失败，等待下一轮巡检`,
			zap.String(`node_uuid`, node.Uuid), zap.Error(err))
	}
}

// secretMatches 申请凭据摘要的常数时间比对。
func secretMatches(wantHash, provided string) bool {
	provided = strings.TrimSpace(provided)
	if strings.Compare(wantHash, ``) == 0 || strings.Compare(provided, ``) == 0 {
		return false
	}
	got := HashApplySecret(provided)
	return subtle.ConstantTimeCompare([]byte(wantHash), []byte(got)) == 1
}
