// apikey.go 本机 API Key 的保管与校验（子节点侧）。
//
// 存储：gopanel_kv 的 (type=nodeagent) 组下
//   - apikey    API Key 密文（ContextNodeAgentAPIKey）；
//   - node_uuid 主节点分配的节点 UUID（明文，Key 必须与它绑定）。
//
// 绑定校验：请求带来的 Key 先解析内嵌 UUID，必须与本机保存的节点 ID 完全
// 一致，再做常数时间比对——把 A 节点的 Key 拿到 B 节点上一定失败。
package nodeagent

import (
	"crypto/subtle"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	hostnodedata "cnb.cool/liumou178/GoPanel/internal/model/hostnode"
	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// saveAPIKey 保存主节点下发的 API Key 与本机节点 UUID（写入前强校验绑定关系）。
func (s *Service) saveAPIKey(nodeUuid, apiKey string) error {
	nodeUuid = strings.TrimSpace(nodeUuid)
	apiKey = strings.TrimSpace(apiKey)
	if strings.Compare(nodeUuid, ``) == 0 || strings.Compare(apiKey, ``) == 0 {
		return berrors.ErrInvalidInput
	}
	if bound := hostnodedata.ParseAPIKeyNode(apiKey); strings.Compare(bound, nodeUuid) != 0 {
		// Key 与节点 ID 不匹配：拒绝落库，避免存下一枚「用不了」的凭据
		return berrors.ErrInvalidInput
	}
	cipher, err := secret.Encrypt(apiKey, secret.ContextNodeAgentAPIKey)
	if err != nil {
		return err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyAPIKey, cipher, `text`); err != nil {
		return err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKeyNodeUuid, nodeUuid, `text`); err != nil {
		return err
	}
	s.storeCache(apiKey, nodeUuid)
	return nil
}

// dropCredentials 清除本机接入凭据（解除接入时调用）。
//
// 注意：子节点侧没有「单独删除 API Key」的入口——Key 只能由主节点删除
// 节点时失效，本机要么保持接入，要么整体解除接入。
func (s *Service) dropCredentials() error {
	if err := s.kv.DeleteValue(nodeagentdata.KVType, nodeagentdata.KVKeyAPIKey); err != nil {
		return err
	}
	if err := s.kv.DeleteValue(nodeagentdata.KVType, nodeagentdata.KVKeyNodeUuid); err != nil {
		return err
	}
	s.storeCache(``, ``)
	return nil
}

// VerifyReason 校验主节点请求携带的 API Key，并给出失败原因。
func (s *Service) VerifyReason(apiKey string) nodeagentdata.VerifyReason {
	apiKey = strings.TrimSpace(apiKey)
	if strings.Compare(apiKey, ``) == 0 {
		return nodeagentdata.VerifyNoToken
	}
	want, nodeUuid, err := s.currentAPIKey()
	if err != nil || strings.Compare(want, ``) == 0 || strings.Compare(nodeUuid, ``) == 0 {
		return nodeagentdata.VerifyNotJoined
	}
	if strings.Compare(hostnodedata.ParseAPIKeyNode(apiKey), nodeUuid) != 0 {
		return nodeagentdata.VerifyMismatch
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(apiKey)) != 1 {
		return nodeagentdata.VerifyMismatch
	}
	return nodeagentdata.VerifyOK
}

// currentAPIKey 读取本机 API Key 明文与节点 UUID（内存缓存优先）。
func (s *Service) currentAPIKey() (apiKey, nodeUuid string, err error) {
	now := time.Now()
	s.mu.Lock()
	if !s.cacheAt.IsZero() && now.Sub(s.cacheAt) < tokenCacheTTL {
		apiKey, nodeUuid = s.apiKey, s.nodeUuid
		s.mu.Unlock()
		return apiKey, nodeUuid, nil
	}
	s.mu.Unlock()

	stored, ok, err := s.kv.GetValue(nodeagentdata.KVType, nodeagentdata.KVKeyAPIKey)
	if err != nil {
		// 读库失败不写缓存，避免把一次瞬时故障固化成一个 TTL
		return ``, ``, err
	}
	if ok {
		if apiKey, err = secret.Decrypt(stored, secret.ContextNodeAgentAPIKey); err != nil {
			// 密文损坏/密钥不匹配：视为未接入（返回空 → 校验必然失败），
			// 但把缓存写上，避免每次请求都解密失败刷日志
			apiKey = ``
		}
	}
	if value, found, getErr := s.kv.GetValue(nodeagentdata.KVType, nodeagentdata.KVKeyNodeUuid); getErr == nil && found {
		nodeUuid = strings.TrimSpace(value)
	}
	s.storeCache(apiKey, nodeUuid)
	return apiKey, nodeUuid, nil
}

// storeCache 写入凭据缓存（调用方已确保落库一致）。
func (s *Service) storeCache(apiKey, nodeUuid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apiKey, s.nodeUuid = apiKey, nodeUuid
	s.cacheAt = time.Now()
}
