package aiassistant

import (
	"encoding/json"
	"strings"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

// ToolSettings 读取工具权限开关（每次直读 KV：改动立即生效，无缓存一致性负担）。
// 读取失败按「全关」处理——权限开关宁可误关，不可误开。
func (s *Service) ToolSettings() aidata.ToolSettings {
	raw, ok, err := kvrepo.New().GetValue(aidata.ToolKVType, aidata.ToolKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return aidata.ToolSettings{}
	}
	st := aidata.ToolSettings{}
	if json.Unmarshal([]byte(raw), &st) != nil {
		return aidata.ToolSettings{}
	}
	return st
}

// SaveToolSettings 更新工具权限开关（nil 字段保持原值），返回最新视图。
func (s *Service) SaveToolSettings(req *aidata.SaveToolSettingsRequest) (*aidata.ToolSettingsView, error) {
	if req == nil {
		return nil, ErrInvalidInput
	}
	st := s.ToolSettings()
	if req.DBQueryEnabled != nil {
		st.DBQueryEnabled = *req.DBQueryEnabled
	}
	if req.APIQueryEnabled != nil {
		st.APIQueryEnabled = *req.APIQueryEnabled
	}
	if req.LogsViewEnabled != nil {
		st.LogsViewEnabled = *req.LogsViewEnabled
	}
	if req.DirectActionEnabled != nil {
		st.DirectActionEnabled = *req.DirectActionEnabled
	}
	if req.MCPManageEnabled != nil {
		st.MCPManageEnabled = *req.MCPManageEnabled
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	if err = kvrepo.New().SetValue(aidata.ToolKVType, aidata.ToolKVKey, string(raw), `json`); err != nil {
		return nil, err
	}
	return s.ToolSettingsView(), nil
}

// ToolSettingsView 工具权限视图（MCP 地址由调用方按请求拼接，这里留空）。
func (s *Service) ToolSettingsView() *aidata.ToolSettingsView {
	st := s.ToolSettings()
	return &aidata.ToolSettingsView{
		DBQueryEnabled:      st.DBQueryEnabled,
		APIQueryEnabled:     st.APIQueryEnabled,
		LogsViewEnabled:     st.LogsViewEnabled,
		DirectActionEnabled: st.DirectActionEnabled,
		MCPManageEnabled:    st.MCPManageEnabled,
	}
}

// MCPManageAvailable 返回 MCP 管理（写操作）开关是否开启。
func (s *Service) MCPManageAvailable() bool {
	return s.ToolSettings().MCPManageEnabled
}

// ToolAvailability 返回各工具是否可用（对话工具声明与 MCP tools/list 共用）。
func (s *Service) ToolAvailability() (dbQuery, apiQuery bool) {
	st := s.ToolSettings()
	return st.DBQueryEnabled, st.APIQueryEnabled
}
