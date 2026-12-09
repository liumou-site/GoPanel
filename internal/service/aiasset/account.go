package aiasset

import (
	"fmt"
	"strings"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

// ListAccounts 账户列表（含批量状态，一次查询避免 N+1）。
func (s *Service) ListAccounts(q *aiassetdata.AccountQuery) ([]aiassetdata.AccountView, error) {
	rows, err := s.repo.ListAccounts(q)
	if err != nil {
		return nil, err
	}
	uuids := make([]string, 0, len(rows))
	for _, row := range rows {
		uuids = append(uuids, row.Uuid)
	}
	statuses, err := s.repo.StatusesByUuids(uuids)
	if err != nil {
		return nil, err
	}
	platforms, err := s.repo.ListPlatforms()
	if err != nil {
		return nil, err
	}
	byUuid := make(map[string]*aiassetdata.Platform, len(platforms))
	for _, p := range platforms {
		byUuid[p.Uuid] = p
	}
	views := make([]aiassetdata.AccountView, 0, len(rows))
	for _, row := range rows {
		views = append(views, s.accountView(row, byUuid[row.PlatformUuid], statuses[row.Uuid]))
	}
	return views, nil
}

// SaveAccount 新增或编辑账户；密钥加密落库，关键字段变化后需重新验证。
func (s *Service) SaveAccount(req *aiassetdata.SaveAccountRequest) (*aiassetdata.AccountView, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.PlatformUuid), ``) == 0 || strings.Compare(strings.TrimSpace(req.Name), ``) == 0 {
		return nil, fmt.Errorf(`%w：所属平台与账户名称不能为空`, ErrInvalidInput)
	}
	platform, err := s.repo.GetPlatform(req.PlatformUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	item := &aiassetdata.Account{}
	oldKey, oldBase, oldModel := ``, ``, ``
	if strings.Compare(req.Uuid, ``) != 0 {
		loaded, err := s.repo.GetAccount(req.Uuid)
		if err != nil {
			return nil, ErrNotFound
		}
		item = loaded
		oldKey, oldBase, oldModel = item.APIKey, item.BaseURL, item.Model
	}
	plainKey := strings.TrimSpace(req.APIKey)
	if strings.Compare(plainKey, ``) == 0 && strings.Compare(item.APIKey, ``) != 0 {
		plainKey, err = secret.Decrypt(item.APIKey, secret.ContextAIAssistantCredential)
		if err != nil {
			return nil, fmt.Errorf(`已保存的 API Key 无法解密：%w`, err)
		}
	}
	if strings.Compare(plainKey, ``) == 0 {
		return nil, ErrKeyMissing
	}
	cipher, err := secret.Encrypt(plainKey, secret.ContextAIAssistantCredential)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSpace(req.BaseURL)
	model := firstNonEmpty(req.Model, platform.DefaultModel)
	item.PlatformUuid, item.Name = req.PlatformUuid, strings.TrimSpace(req.Name)
	item.APIKey, item.KeyMask = cipher, maskKey(plainKey)
	item.BaseURL, item.QuotaURL = base, strings.TrimSpace(req.QuotaURL)
	item.Model, item.VerifyModel = model, firstNonEmpty(model, platform.DefaultModel)
	item.Remark = strings.TrimSpace(req.Remark)
	item.Enabled = req.Enabled
	item.ApplyDefaults()
	if strings.Compare(req.APIKey, ``) != 0 || strings.Compare(item.APIKey, oldKey) != 0 || strings.Compare(item.BaseURL, oldBase) != 0 || strings.Compare(item.Model, oldModel) != 0 || item.Id == 0 {
		item.Verified = false
	}
	if err = s.repo.SaveAccount(item); err != nil {
		return nil, err
	}
	return s.accountViewPtr(item, platform, nil), nil
}

// DeleteAccount 删除账户；被助手绑定或已安装应用引用时拒绝。
func (s *Service) DeleteAccount(uuid string) error {
	if _, err := s.repo.GetAccount(uuid); err != nil {
		return ErrNotFound
	}
	bound, err := s.GetBinding()
	if err != nil {
		return err
	}
	if strings.Compare(bound, uuid) == 0 {
		return fmt.Errorf(`%w：该账户正被运维助手使用，请先切换绑定`, ErrInUse)
	}
	count, err := s.repo.CountInstalledBindings(uuid)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf(`%w：还有 %d 个已安装应用绑定该账户`, ErrInUse, count)
	}
	if err = s.repo.DeleteAccount(uuid); err != nil {
		return err
	}
	return s.repo.DeleteStatus(uuid)
}

// VerifyAccount 检测连接；密钥有效时标记账户已验证（可被应用安装绑定）。
func (s *Service) VerifyAccount(uuid string) (*aiassetdata.AccountStatusView, error) {
	resolved, err := s.Resolve(uuid)
	if err != nil {
		return nil, err
	}
	result := s.checkHealth(resolved)
	if result.KeyValid {
		account, err := s.repo.GetAccount(uuid)
		if err != nil {
			return nil, err
		}
		account.Verified = true
		if err = s.repo.SaveAccount(account); err != nil {
			return nil, err
		}
	}
	status, err := s.saveHealth(uuid, result)
	if err != nil {
		return nil, err
	}
	return s.statusView(status), nil
}

func (s *Service) accountView(a *aiassetdata.Account, p *aiassetdata.Platform, st *aiassetdata.AccountStatus) aiassetdata.AccountView {
	view := s.accountViewPtr(a, p, st)
	return *view
}

func (s *Service) accountViewPtr(a *aiassetdata.Account, p *aiassetdata.Platform, st *aiassetdata.AccountStatus) *aiassetdata.AccountView {
	view := &aiassetdata.AccountView{
		Uuid: a.Uuid, PlatformUuid: a.PlatformUuid, Name: a.Name,
		KeyMask: a.KeyMask, HasKey: strings.Compare(a.APIKey, ``) != 0, BaseURL: firstNonEmpty(a.BaseURL, platformBase(p)),
		QuotaURL: a.QuotaURL, Model: a.Model, Verified: a.Verified,
		Enabled: a.Enabled, Remark: a.Remark, Updated: a.Updated,
	}
	if p != nil {
		view.PlatformName, view.PlatformKey, view.EnvKey = p.Name, p.Key, p.EnvKey
	}
	if st != nil {
		view.Status = s.statusView(st)
	}
	return view
}

func platformBase(p *aiassetdata.Platform) string {
	if p == nil {
		return ``
	}
	return p.BaseURL
}
