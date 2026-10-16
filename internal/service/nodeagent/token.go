// token.go 本机接入令牌的保管与校验（子节点侧）。
//
// 存储：nging_kv 表的 (type=nodeagent, key=token)，值经 internal/secret
// 加密（ContextNodeAgentToken），库中无明文。
//
// 缓存：反代链路上每次请求都要校验，为避免逐次查库解密，读路径带 TTL 内存缓存；
// 写入与清除立即失效缓存并回写一次，保证校验口径与落库一致。
package nodeagent

import (
	"crypto/subtle"
	"strings"
	"time"

	nodeagentdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/nodeagent"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
)

// saveToken 保存接入令牌（明文入参，落库前加密）并刷新缓存。
// 由 SetJoin 编排调用——「接入」是地址 + 令牌的整体动作，不单独暴露。
func (s *Service) saveToken(plain string) error {
	plain = strings.TrimSpace(plain)
	if plain == `` {
		return berrors.ErrInvalidInput
	}
	stored, err := secret.Encrypt(plain, secret.ContextNodeAgentToken)
	if err != nil {
		return err
	}
	if err := s.kv.SetValue(nodeagentdata.KVType, nodeagentdata.KVKey, stored, `text`); err != nil {
		return err
	}
	s.storeCache(plain)
	return nil
}

// dropToken 清除接入令牌（幂等）；清除后 /api/agent/* 一律 401。
func (s *Service) dropToken() error {
	if err := s.kv.DeleteValue(nodeagentdata.KVType, nodeagentdata.KVKey); err != nil {
		return err
	}
	s.storeCache(``)
	return nil
}

// Verify 校验主节点请求携带的令牌是否与本机保存的一致。
//
// 未配置令牌、解密失败、空令牌一律返回 false（不降级放行）。
// 比对走 constant-time，避免按字节比较泄漏令牌前缀信息。
func (s *Service) Verify(token string) bool { return s.VerifyReason(token) == nodeagentdata.VerifyOK }

// VerifyReason 校验令牌并给出结论（Verify 的带原因版本，供鉴权中间件留痕）。
func (s *Service) VerifyReason(token string) nodeagentdata.VerifyReason {
	token = strings.TrimSpace(token)
	if token == `` {
		return nodeagentdata.VerifyNoToken
	}
	want, err := s.currentToken()
	if err != nil || want == `` {
		return nodeagentdata.VerifyNotJoined
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(token)) == 1 {
		return nodeagentdata.VerifyOK
	}
	return nodeagentdata.VerifyMismatch
}

// currentToken 读取本机接入令牌明文（内存缓存优先）。
func (s *Service) currentToken() (string, error) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cacheAt.IsZero() && now.Sub(s.cacheAt) < tokenCacheTTL {
		return s.token, nil
	}
	stored, ok, err := s.kv.GetValue(nodeagentdata.KVType, nodeagentdata.KVKey)
	if err != nil {
		// 读库失败不写缓存，避免把一次瞬时故障固化成一个 TTL
		return ``, err
	}
	plain := ``
	if ok {
		if plain, err = secret.Decrypt(stored, secret.ContextNodeAgentToken); err != nil {
			// 密文损坏/密钥不匹配：视为未接入（返回空令牌 → 校验必然失败），
			// 但把缓存写上，避免每次请求都解密失败刷日志
			plain = ``
		}
	}
	s.token, s.cacheAt = plain, now
	return plain, nil
}

// storeCache 写入缓存（调用方已确保令牌已落库）。
func (s *Service) storeCache(plain string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token, s.cacheAt = plain, time.Now()
}
