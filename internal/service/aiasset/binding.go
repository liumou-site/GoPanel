package aiasset

import (
	"errors"
	"strings"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	// KVType / KVBindingKey 运维助手当前绑定账户的存储坐标（旧 config 键不再读取）。
	KVType       = `aiassistant`
	KVBindingKey = `active_account`
)

// ErrNoBinding 运维助手尚未绑定账户。
var ErrNoBinding = errors.New(`运维助手尚未绑定 AI 平台账户，请先在账户资产中选择`)

// GetBinding 返回当前绑定的账户 UUID（空串表示未绑定）。
func (s *Service) GetBinding() (string, error) {
	raw, ok, err := kvrepo.New().GetValue(KVType, KVBindingKey)
	if err != nil || !ok {
		return ``, err
	}
	return strings.TrimSpace(raw), nil
}

// SetBinding 绑定/解绑运维助手使用的账户；仅允许已验证且启用的账户。
func (s *Service) SetBinding(uuid string) error {
	uuid = strings.TrimSpace(uuid)
	if strings.Compare(uuid, ``) != 0 {
		account, err := s.repo.GetAccount(uuid)
		if err != nil {
			return ErrNotFound
		}
		if strings.Compare(account.Enabled, aiassetdata.EnabledOn) != 0 {
			return errors.New(`该账户已停用，无法绑定`)
		}
		if !account.Verified {
			return ErrNotVerified
		}
	}
	return kvrepo.New().SetValue(KVType, KVBindingKey, uuid, `text`)
}

// ResolveBinding 解析运维助手当前绑定账户为可用参数。
func (s *Service) ResolveBinding() (*Resolved, error) {
	uuid, err := s.GetBinding()
	if err != nil {
		return nil, err
	}
	if strings.Compare(uuid, ``) == 0 {
		return nil, ErrNoBinding
	}
	resolved, err := s.Resolve(uuid)
	if err != nil {
		return nil, ErrNoBinding
	}
	return resolved, nil
}

// BindingView 运维助手配置页展示的当前绑定账户（含状态与余额）。
func (s *Service) BindingView() (*aiassetdata.BindingView, error) {
	uuid, err := s.GetBinding()
	if err != nil {
		return nil, err
	}
	view := &aiassetdata.BindingView{AccountUuid: uuid}
	if strings.Compare(uuid, ``) == 0 {
		return view, nil
	}
	account, err := s.repo.GetAccount(uuid)
	if err != nil {
		return view, nil
	}
	platform, _ := s.repo.GetPlatform(account.PlatformUuid)
	status, _ := s.repo.GetStatus(uuid)
	item := s.accountView(account, platform, status)
	view.Account = &item
	return view, nil
}
