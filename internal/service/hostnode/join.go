// join.go 注册命令签发与节点自助注册。
//
// 核心语义：**节点记录只能由节点自己创建**。主节点不「添加节点」——
// 它只做两件事：
//
//  1. IssueCommand：生成一枚注册令牌（node_join 行），明文随响应返回一次，
//     由前端拼成 `gopanel -node-join=<主节点地址> -node-token=<令牌>` 命令；
//  2. Register：节点在子节点上执行该命令（或填「本机接入」表单）时，
//     带 X-Node-Token 头向主节点 POST /api/agent/register 自报身份，
//     主节点校验令牌通过后才创建 host_node 记录。
//
// 因此主节点侧不存在任何「凭空新增节点」的入口；未执行的令牌只是
// 一行未消费的 node_join，不出现在节点列表里。
package hostnode

import (
	"crypto/subtle"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	hostnodedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/hostnode"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"cnb.cool/liumou_site/Panel/GoPanel/internal/util"
)

// IssueCommand 签发注册命令令牌（不创建任何节点记录）。
//
// 第二个设计约束：令牌明文只在本响应里出现一次，库中仅存密文
// （ContextHostNodeToken）；丢失只能重新签发。
func (s *Service) IssueCommand(remark string) (*hostnodedata.TokenResult, error) {
	plain := newToken()
	if plain == `` {
		return nil, berrors.ErrInvalidInput
	}
	token, err := EncryptToken(plain)
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.NodeJoin{Token: token, Remark: remark}
	if err := s.repo.CreateJoin(m); err != nil {
		return nil, err
	}
	// 签发是「允许一台机器开始受本面板管理」的起点，留痕便于事后回答
	// 「这枚令牌是什么时候发出去的」。**不记令牌明文**。
	logger.Info(`签发节点注册命令`,
		zap.String(`join_uuid`, m.Uuid),
		zap.String(`remark`, m.Remark))
	return &hostnodedata.TokenResult{Token: plain}, nil
}

// Register 节点自助注册：校验令牌 → 创建（或刷新）host_node 记录。
//
// 三条受理路径：
//  1. 令牌命中未消费的 node_join → 创建新节点（首次注册）；
//  2. 令牌命中已消费的 node_join → 同一枚命令重复执行，刷新既有节点；
//  3. 令牌未命中任何 node_join，但命中某台已注册节点的令牌
//     （主节点重置令牌后节点用新令牌重注册）→ 刷新该节点。
//
// 其余一律 ErrUnauthorized：主节点从此无法被「凭空添加」。
func (s *Service) Register(token string, in *hostnodedata.RegisterInput) (*hostnodedata.RegisterResult, error) {
	token = strings.TrimSpace(token)
	if token == `` || in == nil {
		return nil, berrors.ErrInvalidInput
	}
	if join := s.matchJoin(token); join != nil {
		if join.UsedAt > 0 && join.NodeUuid != `` {
			return s.reregisterNode(join.NodeUuid, in)
		}
		return s.registerNewNode(join, token, in)
	}
	if node := s.matchNode(token); node != nil {
		return s.reregisterNode(node.Uuid, in)
	}
	return nil, berrors.ErrUnauthorized
}

// matchJoin 在注册令牌里找与入参明文一致的一枚（逐枚解密 + 常数时间比对）。
func (s *Service) matchJoin(token string) *hostnodedata.NodeJoin {
	joins, err := s.repo.ListJoins()
	if err != nil {
		logger.Error(`节点注册失败：读取注册令牌出错`, zap.Error(err))
		return nil
	}
	for _, join := range joins {
		plain, err := DecryptToken(join.Token)
		if err != nil {
			continue // 密文损坏 / 密钥轮换：跳过该枚，不影响其余
		}
		if tokensEqual(plain, token) {
			return join
		}
	}
	return nil
}

// matchNode 在已注册节点里找与入参明文一致的一枚（重置令牌后重注册的场景）。
func (s *Service) matchNode(token string) *hostnodedata.HostNode {
	nodes, _, err := s.repo.List(&hostnodedata.QueryRequest{Size: -1})
	if err != nil {
		logger.Error(`节点注册失败：读取节点列表出错`, zap.Error(err))
		return nil
	}
	for _, node := range nodes {
		plain, err := DecryptToken(node.Token)
		if err != nil {
			continue
		}
		if tokensEqual(plain, token) {
			return node
		}
	}
	return nil
}

// registerNewNode 消费注册令牌并创建节点记录（首次注册）。
func (s *Service) registerNewNode(join *hostnodedata.NodeJoin, token string, in *hostnodedata.RegisterInput) (*hostnodedata.RegisterResult, error) {
	tokenCipher, err := EncryptToken(token)
	if err != nil {
		return nil, err
	}
	name, err := s.uniqueNodeName(in.Hostname)
	if err != nil {
		return nil, err
	}
	m := &hostnodedata.HostNode{
		Name:    name,
		Address: in.Address,
		Token:   tokenCipher,
		Remark:  join.Remark,
	}
	m.ApplyDefaults()
	if err := s.repo.Create(m); err != nil {
		return nil, err
	}
	join.UsedAt = util.ToUint(time.Now().Unix())
	join.NodeUuid = m.Uuid
	if err := s.repo.UpdateJoin(join); err != nil {
		// 节点已建成，仅消费回写失败：不阻断注册，留痕待人工对齐
		logger.Warn(`注册令牌消费回写失败`,
			zap.String(`join_uuid`, join.Uuid), zap.String(`node_uuid`, m.Uuid), zap.Error(err))
	}
	logger.Info(`节点自助注册成功`,
		zap.String(`node_uuid`, m.Uuid),
		zap.String(`node_name`, m.Name),
		zap.String(`address`, m.Address))
	// 注册完立即探测一次（异步，不拖慢注册响应）：省得用户回到主节点
	// 还要手动点一次「检查」才能看到在线状态。
	go s.probeAfterRegister(m)
	return &hostnodedata.RegisterResult{Uuid: m.Uuid, Name: m.Name}, nil
}

// probeAfterRegister 注册后的补探测：异步执行，失败只留 Debug 级日志
// （节点刚注册时面板可能还没起来，等下一轮巡检自然会恢复）。
func (s *Service) probeAfterRegister(node *hostnodedata.HostNode) {
	if _, err := s.CheckEntity(node); err != nil {
		logger.Debug(`注册后补探测失败，等待下一轮巡检`,
			zap.String(`node_uuid`, node.Uuid), zap.Error(err))
	}
}

// reregisterNode 刷新既有节点的接入信息（同一枚命令重复执行，或重置令牌后重注册）。
//
// 名称不改名（改名走编辑动作）；**地址只在主节点侧为空时才采纳节点自报值**：
// 节点自推断的地址（多网卡 / NAT 下）可能不可达，而管理员可以在主节点侧
// 改地址，重注册不该把改好的地址又冲掉。
func (s *Service) reregisterNode(uuid string, in *hostnodedata.RegisterInput) (*hostnodedata.RegisterResult, error) {
	old, err := s.loadEntity(uuid)
	if err != nil {
		return nil, err
	}
	address := old.Address
	if address == `` {
		address = strings.TrimSpace(in.Address)
	}
	m := &hostnodedata.HostNode{Id: old.Id, Uuid: old.Uuid, Name: old.Name, Address: address, Token: old.Token, Remark: old.Remark}
	m.ApplyDefaults()
	if err := s.repo.Update(m); err != nil {
		return nil, err
	}
	logger.Info(`节点重新注册（刷新接入信息）`,
		zap.String(`node_uuid`, m.Uuid),
		zap.String(`node_name`, m.Name),
		zap.String(`address`, m.Address))
	go s.probeAfterRegister(m)
	return &hostnodedata.RegisterResult{Uuid: m.Uuid, Name: m.Name}, nil
}

// uniqueNodeName 由节点主机名推导唯一节点名：重名追加 -2 / -3 … 序号。
func (s *Service) uniqueNodeName(hostname string) (string, error) {
	base := strings.TrimSpace(hostname)
	if base == `` {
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

// tokensEqual 令牌明文的常数时间比对。等长是令牌的固有属性（64 位十六进制），
// 长度不同直接判不等只是快速路径，不构成额外泄漏。
func tokensEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
