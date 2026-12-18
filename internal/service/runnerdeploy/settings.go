// settings.go runner-go 接入设置与本地状态的 KV 存取。
package runnerdeploy

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	kvTypeSystem    = `system`
	kvKeyRunnerLink = `runner_link`
	kvKeyLinkState  = `runner_link_state`
)

// storedRunnerLinkSettings 持久化结构（含一次性接入令牌，不直接返回前端）。
type storedRunnerLinkSettings struct {
	Enabled            bool   `json:"enabled"`
	URL                string `json:"url"`
	Name               string `json:"name"`
	Tags               string `json:"tags"`
	Capacity           int    `json:"capacity"`
	EnrollmentToken    string `json:"enrollment_token,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	UpdatedAt          int64  `json:"updated_at"`
}

// LoadSettings 读取 runner-go 接入设置（未配置时返回默认值）。
func LoadSettings() settingsdata.RunnerLinkSettings {
	raw, ok, err := kvrepo.New().GetValue(kvTypeSystem, kvKeyRunnerLink)
	if err != nil || !ok {
		cfg := settingsdata.RunnerLinkSettings{Tags: settingsdata.DefaultRunnerLinkTags, Capacity: 1}
		return cfg
	}
	var stored storedRunnerLinkSettings
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return settingsdata.RunnerLinkSettings{Tags: settingsdata.DefaultRunnerLinkTags, Capacity: 1}
	}
	cfg := settingsdata.RunnerLinkSettings{
		Enabled: stored.Enabled, URL: stored.URL, Name: stored.Name, Tags: stored.Tags,
		Capacity: stored.Capacity, EnrollmentToken: stored.EnrollmentToken,
		InsecureSkipVerify: stored.InsecureSkipVerify, UpdatedAt: stored.UpdatedAt,
	}
	settingsdata.NormalizeRunnerLinkSettings(&cfg)
	return cfg
}

// SaveSettings 保存 runner-go 接入设置；接入令牌留空时沿用已保存的令牌。
func SaveSettings(req settingsdata.SaveRunnerLinkRequest) (settingsdata.RunnerLinkSettings, error) {
	prev := LoadSettings()
	cfg := settingsdata.RunnerLinkSettings{
		Enabled: req.Enabled, URL: req.URL, Name: req.Name, Tags: req.Tags,
		Capacity: req.Capacity, InsecureSkipVerify: req.InsecureSkipVerify,
		EnrollmentToken: strings.TrimSpace(req.EnrollmentToken),
	}
	settingsdata.NormalizeRunnerLinkSettings(&cfg)
	if len(cfg.URL) == 0 {
		return cfg, fmt.Errorf(`请填写 runner-go 管理地址`)
	}
	if !strings.HasPrefix(strings.ToLower(cfg.URL), `https://`) && !strings.HasPrefix(strings.ToLower(cfg.URL), `http://`) {
		return cfg, fmt.Errorf(`runner-go 管理地址需以 https:// 或 http:// 开头`)
	}
	if len(cfg.EnrollmentToken) == 0 {
		cfg.EnrollmentToken = prev.EnrollmentToken
	}
	if len(cfg.Name) == 0 {
		cfg.Name = `gopanel`
	}
	cfg.UpdatedAt = time.Now().Unix()
	stored := storedRunnerLinkSettings{
		Enabled: cfg.Enabled, URL: cfg.URL, Name: cfg.Name, Tags: cfg.Tags,
		Capacity: cfg.Capacity, EnrollmentToken: cfg.EnrollmentToken,
		InsecureSkipVerify: cfg.InsecureSkipVerify, UpdatedAt: cfg.UpdatedAt,
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return cfg, err
	}
	if err := kvrepo.New().SetValue(kvTypeSystem, kvKeyRunnerLink, string(raw), `json`); err != nil {
		return cfg, fmt.Errorf(`保存接入设置失败: %w`, err)
	}
	cfg.EnrollmentTokenSet = len(cfg.EnrollmentToken) != 0
	return cfg, nil
}

func loadState() settingsdata.RunnerLinkState {
	var state settingsdata.RunnerLinkState
	raw, ok, err := kvrepo.New().GetValue(kvTypeSystem, kvKeyLinkState)
	if err != nil || !ok {
		return state
	}
	_ = json.Unmarshal([]byte(raw), &state)
	return state
}

func saveState(state settingsdata.RunnerLinkState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return kvrepo.New().SetValue(kvTypeSystem, kvKeyLinkState, string(raw), `json`)
}

func clearStateToken() {
	state := loadState()
	state.Token = ``
	state.RunnerID = 0
	_ = saveState(state)
}
