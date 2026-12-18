// runner_link.go runner-go 管理端接入配置与运行状态模型。
//
// 面板在「自动化部署」页填写 runner-go 管理地址与一次性接入令牌后，
// 主动向 runner-go 注册为免源码部署节点（能力含 image_deploy），由面板
// 轮询领取镜像更新任务并回传进度，不需要 runner-go 反向连接面板。
package settings

import "strings"

const (
	// DefaultRunnerLinkTags 接入时默认的节点标签。
	DefaultRunnerLinkTags = `deploy`
	// RunnerLinkCapabilities 面板上报的部署节点能力：镜像 / 二进制 / 原生包更新，不声明 git / shell。
	RunnerLinkCapabilities = `deploy,docker,compose,image_deploy,binary_deploy,package_deploy`
)

// RunnerLinkSettings runner-go 接入设置（持久化于 KV system.runner_link）。
type RunnerLinkSettings struct {
	Enabled            bool   `json:"enabled"`
	URL                string `json:"url"`
	Name               string `json:"name"`
	Tags               string `json:"tags"`
	Capacity           int    `json:"capacity"`
	EnrollmentToken    string `json:"-"`
	EnrollmentTokenSet bool   `json:"enrollment_token_set"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	UpdatedAt          int64  `json:"updated_at"`
}

// SaveRunnerLinkRequest 保存 runner-go 接入设置请求。
type SaveRunnerLinkRequest struct {
	Enabled            bool   `json:"enabled"`
	URL                string `json:"url"`
	Name               string `json:"name"`
	Tags               string `json:"tags"`
	Capacity           int    `json:"capacity"`
	EnrollmentToken    string `json:"enrollment_token"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

// RunnerLinkState 接入后的本地状态（KV system.runner_link_state）。
type RunnerLinkState struct {
	RunnerID     uint   `json:"runner_id"`
	Token        string `json:"token"`
	RegisteredAt int64  `json:"registered_at"`
}

// RunnerLinkStatus 面板展示的接入运行状态。
type RunnerLinkStatus struct {
	Enabled       bool   `json:"enabled"`
	Registered    bool   `json:"registered"`
	Connected     bool   `json:"connected"`
	RunnerID      uint   `json:"runner_id"`
	State         string `json:"state"`
	LastError     string `json:"last_error"`
	LastHeartbeat int64  `json:"last_heartbeat"`
	CurrentRun    string `json:"current_run"`
	ServerVersion string `json:"server_version"`
	LastJobAt     int64  `json:"last_job_at"`
	LastJobID     string `json:"last_job_id"`
	LastJobResult string `json:"last_job_result"`
}

// NormalizeRunnerLinkSettings 归一化设置字段。
func NormalizeRunnerLinkSettings(cfg *RunnerLinkSettings) {
	if cfg == nil {
		return
	}
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), `/`)
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Tags = normalizeRunnerLinkTags(cfg.Tags)
	if len(cfg.Tags) == 0 {
		cfg.Tags = DefaultRunnerLinkTags
	}
	if cfg.Capacity <= 0 {
		cfg.Capacity = 1
	}
	if cfg.Capacity > 64 {
		cfg.Capacity = 64
	}
	cfg.EnrollmentTokenSet = len(strings.TrimSpace(cfg.EnrollmentToken)) != 0
}

func normalizeRunnerLinkTags(raw string) string {
	parts := strings.Split(raw, `,`)
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) == 0 {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	return strings.Join(out, `,`)
}
