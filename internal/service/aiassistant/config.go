package aiassistant

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	aiassetsvc "cnb.cool/liumou178/GoPanel/internal/service/aiasset"
)

// 配置域错误（handler 按类型翻译为统一提示）。
var (
	ErrInvalidInput = errors.New(`参数不合法`)
	ErrNotFound     = errors.New(`AI 服务配置不存在`)
	ErrKeyMissing   = errors.New(`请先填写 API Key`)
	ErrNoActive     = errors.New(`尚未配置或未启用 AI 服务`)
)

// Service AI 助手业务服务。
type Service struct {
	mu       sync.RWMutex
	cache    *aidata.ConfigStore
	loaded   bool
	modelsMu sync.Mutex
	models   map[string]modelCacheEntry
}

// modelCacheEntry /models 清单缓存项。
type modelCacheEntry struct {
	models []string
	expire time.Time
}

// NewService 创建服务实例（配置与模型清单缓存均为进程内状态）。
func NewService() *Service {
	return &Service{models: make(map[string]modelCacheEntry)}
}

// Save 新增或编辑一组配置；APIKey 留空沿用旧值，官方服务商校验模型命中官方清单。
func (s *Service) Save(req *aidata.SaveConfigRequest) (*aidata.ConfigView, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.Model), ``) == 0 {
		return nil, fmt.Errorf(`%w：模型不能为空`, ErrInvalidInput)
	}
	base, err := ResolveBaseURL(req.Provider, req.BaseURL)
	if err != nil {
		return nil, fmt.Errorf(`%w：%v`, ErrInvalidInput, err)
	}
	st := s.store()
	var target *aidata.AiConfig
	if strings.Compare(req.ID, ``) != 0 {
		target = st.Find(req.ID)
		if target == nil {
			return nil, ErrNotFound
		}
	} else {
		target = &aidata.AiConfig{ID: newConfigID()}
		st.Items = append(st.Items, target)
	}
	plainKey := strings.TrimSpace(req.APIKey)
	if strings.Compare(plainKey, ``) == 0 && strings.Compare(target.APIKey, ``) != 0 {
		plainKey, err = secret.Decrypt(target.APIKey, secret.ContextAIAssistantCredential)
		if err != nil {
			return nil, fmt.Errorf(`已保存的 API Key 无法解密：%w`, err)
		}
	}
	if strings.Compare(plainKey, ``) == 0 {
		return nil, ErrKeyMissing
	}
	model := strings.TrimSpace(req.Model)
	if IsOfficial(req.Provider) {
		if err = s.validateOfficialModel(req.Provider, base, model, plainKey); err != nil {
			return nil, err
		}
	}
	name := strings.TrimSpace(req.Name)
	if strings.Compare(name, ``) == 0 {
		name = providerName(req.Provider)
	}
	cipher, err := secret.Encrypt(plainKey, secret.ContextAIAssistantCredential)
	if err != nil {
		return nil, fmt.Errorf(`API Key 加密失败：%w`, err)
	}
	target.Name, target.Provider, target.BaseURL = name, req.Provider, base
	target.Model, target.APIKey = model, cipher
	target.KeyMask, target.UpdatedAt = maskKey(plainKey), time.Now().Unix()
	if strings.Compare(st.ActiveID, ``) == 0 {
		st.ActiveID = target.ID
	}
	if err = s.persist(st); err != nil {
		return nil, fmt.Errorf(`保存 AI 服务配置失败：%w`, err)
	}
	return &aidata.ConfigView{
		ID: target.ID, Name: target.Name, Provider: target.Provider,
		BaseURL: target.BaseURL, Model: target.Model, KeyMask: target.KeyMask,
		HasKey: true, UpdatedAt: target.UpdatedAt,
	}, nil
}

// validateOfficialModel 官方服务商保存时强制校验模型命中 /models 清单。
func (s *Service) validateOfficialModel(p aidata.Provider, base, model, key string) error {
	rc := &ResolvedConfig{Provider: p, BaseURL: base, Model: model, APIKey: key}
	models, err := s.FetchModels(rc)
	if err != nil {
		return fmt.Errorf(`%w：无法获取官方模型清单（%v）`, ErrInvalidInput, err)
	}
	if !containsModel(models, model) {
		return fmt.Errorf(`%w：所选模型不在官方清单中，请从下拉列表重新选择`, ErrInvalidInput)
	}
	return nil
}

// Activate 切换当前启用的配置。
func (s *Service) Activate(id string) error {
	st := s.store()
	if st.Find(id) == nil {
		return ErrNotFound
	}
	st.ActiveID = id
	return s.persist(st)
}

// Delete 删除配置；删除的是启用项时自动切换到第一组。
func (s *Service) Delete(id string) error {
	st := s.store()
	kept := make([]*aidata.AiConfig, 0, len(st.Items))
	found := false
	for _, item := range st.Items {
		if item != nil && strings.Compare(item.ID, id) == 0 {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return ErrNotFound
	}
	st.Items = kept
	if strings.Compare(st.ActiveID, id) == 0 {
		st.ActiveID = ``
		if len(kept) > 0 {
			st.ActiveID = kept[0].ID
		}
	}
	return s.persist(st)
}

// ActiveResolved 返回运维助手当前绑定账户的可用参数（含解密后的明文 Key）。
func (s *Service) ActiveResolved() (*ResolvedConfig, error) {
	r, err := aiassetsvc.Svc.ResolveBinding()
	if err != nil {
		return nil, err
	}
	return fromAsset(r), nil
}

// ResolvedByID 按账户 UUID 返回可用参数；空 ID 回退当前绑定账户。
func (s *Service) ResolvedByID(id string) (*ResolvedConfig, error) {
	if strings.Compare(id, ``) == 0 {
		return s.ActiveResolved()
	}
	r, err := aiassetsvc.Svc.Resolve(id)
	if err != nil {
		return nil, err
	}
	return fromAsset(r), nil
}

// fromAsset 把资产域解析结果转换为对话链路使用的参数契约。
func fromAsset(r *aiassetsvc.Resolved) *ResolvedConfig {
	return &ResolvedConfig{
		Provider: aidata.Provider(r.PlatformKey), BaseURL: r.BaseURL,
		Model: r.Model, APIKey: r.APIKey,
	}
}

// ResolveDraft 把弹窗草稿解析成可用参数；留空字段沿用已存配置。
// 返回的 Model 允许为空（拉取模型清单时无需模型名），是否必填由调用方按场景把关。
func (s *Service) ResolveDraft(d *aidata.AiDraft) (*ResolvedConfig, error) {
	if d == nil {
		return nil, ErrInvalidInput
	}
	var stored *aidata.AiConfig
	if strings.Compare(d.ConfigID, ``) != 0 {
		stored = s.store().Find(d.ConfigID)
		if stored == nil {
			return nil, ErrNotFound
		}
	}
	provider, base, model := d.Provider, d.BaseURL, strings.TrimSpace(d.Model)
	if stored != nil {
		if strings.Compare(string(provider), ``) == 0 {
			provider = stored.Provider
		}
		if strings.Compare(base, ``) == 0 {
			base = stored.BaseURL
		}
		if strings.Compare(model, ``) == 0 {
			model = stored.Model
		}
	}
	resolvedBase, err := ResolveBaseURL(provider, base)
	if err != nil {
		return nil, fmt.Errorf(`%w：%v`, ErrInvalidInput, err)
	}
	key := strings.TrimSpace(d.APIKey)
	if strings.Compare(key, ``) == 0 && stored != nil {
		key, err = secret.Decrypt(stored.APIKey, secret.ContextAIAssistantCredential)
		if err != nil {
			return nil, fmt.Errorf(`已保存的 API Key 无法解密：%w`, err)
		}
	}
	if strings.Compare(key, ``) == 0 {
		return nil, ErrKeyMissing
	}
	return &ResolvedConfig{Provider: provider, BaseURL: resolvedBase, Model: model, APIKey: key}, nil
}
