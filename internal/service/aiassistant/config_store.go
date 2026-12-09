package aiassistant

import (
	"encoding/json"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// store 读取配置集合（首次从 KV 载入，之后走内存缓存）。
func (s *Service) store() *aidata.ConfigStore {
	s.mu.RLock()
	cached, loaded := s.cache, s.loaded
	s.mu.RUnlock()
	if loaded && cached != nil {
		return cached.Clone()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		s.cache = loadStore()
		s.loaded = true
	}
	return s.cache.Clone()
}

// loadStore 从 KV 反序列化配置；无记录/损坏时返回空集合，不阻塞启动。
func loadStore() *aidata.ConfigStore {
	raw, ok, err := kvrepo.New().GetValue(aidata.KVType, aidata.KVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return &aidata.ConfigStore{Items: []*aidata.AiConfig{}}
	}
	st := &aidata.ConfigStore{}
	if json.Unmarshal([]byte(raw), st) != nil {
		return &aidata.ConfigStore{Items: []*aidata.AiConfig{}}
	}
	return st
}

// persist 写回 KV 并刷新缓存。
func (s *Service) persist(st *aidata.ConfigStore) error {
	if st.Items == nil {
		st.Items = []*aidata.AiConfig{}
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err = kvrepo.New().SetValue(aidata.KVType, aidata.KVKey, string(raw), `json`); err != nil {
		return err
	}
	s.mu.Lock()
	s.cache, s.loaded = st.Clone(), true
	s.mu.Unlock()
	return nil
}

// List 返回脱敏配置列表与服务商元信息。
func (s *Service) List() *aidata.ConfigListView {
	st := s.store()
	view := &aidata.ConfigListView{
		List:      make([]aidata.ConfigView, 0, len(st.Items)),
		ActiveID:  st.ActiveID,
		Providers: Providers(),
	}
	for _, item := range st.Items {
		if item != nil {
			view.List = append(view.List, toView(item))
		}
	}
	return view
}

// toView 配置实体转脱敏视图。
func toView(item *aidata.AiConfig) aidata.ConfigView {
	return aidata.ConfigView{
		ID: item.ID, Name: item.Name, Provider: item.Provider,
		BaseURL: item.BaseURL, Model: item.Model, KeyMask: item.KeyMask,
		HasKey: strings.Compare(item.APIKey, ``) != 0, UpdatedAt: item.UpdatedAt,
	}
}
