// client.go runner-go Agent 协议的最小 HTTP 客户端（注册 / 心跳 / 领取 / 事件 / 完成）。
package runnerdeploy

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// errUnauthorized 代理令牌失效，需要重新注册。
var errUnauthorized = errors.New(`runner-go 接入令牌已失效`)

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type registerRequest struct {
	RegistrationToken string `json:"registration_token"`
	PreviousToken     string `json:"previous_token,omitempty"`
	Name              string `json:"name"`
	Tags              string `json:"tags"`
	Capabilities      string `json:"capabilities,omitempty"`
	Capacity          int    `json:"capacity"`
	CPUCores          int    `json:"cpu_cores"`
	MemoryMB          int    `json:"memory_mb"`
	Version           string `json:"version"`
	Address           string `json:"address"`
	Hostname          string `json:"hostname"`
	OS                string `json:"os"`
	Arch              string `json:"arch"`
}

type registerResponse struct {
	RunnerID             uint   `json:"runner_id"`
	Token                string `json:"token"`
	HeartbeatIntervalSec int    `json:"heartbeat_interval_seconds"`
	PollIntervalSec      int    `json:"poll_interval_seconds"`
	LeaseSeconds         int    `json:"lease_seconds"`
}

type heartbeatRequest struct {
	CurrentRuns  int    `json:"current_runs"`
	Version      string `json:"version"`
	Address      string `json:"address"`
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	Tags         string `json:"tags"`
	Capabilities string `json:"capabilities,omitempty"`
	CPUCores     int    `json:"cpu_cores"`
	MemoryMB     int    `json:"memory_mb"`
}

type heartbeatResponse struct {
	RunnerID     uint   `json:"runner_id"`
	CancelRunIDs []uint `json:"cancel_run_ids"`
}

type job struct {
	RunID                uint   `json:"run_id"`
	Kind                 string `json:"kind"`
	DeployMode           string `json:"deploy_mode"`
	DeployImages         string `json:"deploy_images"`
	DeployAppIdent       string `json:"deploy_app_ident"`
	DeployArtifactVer    string `json:"deploy_artifact_version"`
	DeployArtifactURL    string `json:"deploy_artifact_url"`
	DeployArtifactName   string `json:"deploy_artifact_name"`
	DeployArtifactSHA256 string `json:"deploy_artifact_sha256"`
	DeployArtifactSize   int64  `json:"deploy_artifact_size"`
	DeploymentID         uint   `json:"deployment_id"`
	DeploymentName       string `json:"deployment_name"`
	DeployEnvironment    string `json:"deploy_environment"`
	DeployComposeContent string `json:"deploy_compose_content"`
	DeployHealthWaitSec  int    `json:"deploy_health_wait_sec"`
	DeployHealthURL      string `json:"deploy_health_url"`
	DeployPullImages     bool   `json:"deploy_pull_images"`
	Title                string `json:"title"`
	SHA                  string `json:"sha"`
	Ref                  string `json:"ref"`
	ProjectName          string `json:"project_name"`
}

type eventItem struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Log      string    `json:"log,omitempty"`
	TaskID   string    `json:"task_id,omitempty"`
	TaskName string    `json:"task_name,omitempty"`
	Status   string    `json:"status,omitempty"`
	Error    string    `json:"error,omitempty"`
}

type eventsRequest struct {
	Seq    int64       `json:"seq"`
	Events []eventItem `json:"events"`
}

type completeRequest struct {
	Status            string     `json:"status"`
	Error             string     `json:"error"`
	Result            string     `json:"result,omitempty"`
	SHA               string     `json:"sha"`
	ComposeContent    string     `json:"compose_content,omitempty"`
	ChangedFiles      []string   `json:"changed_files"`
	ChangedFilesKnown bool       `json:"changed_files_known"`
	StartedAt         *time.Time `json:"started_at"`
	FinishedAt        *time.Time `json:"finished_at"`
}

// agentClient 访问 runner-go 管理端 /api/v1/agent。
type agentClient struct {
	base  string
	http  *http.Client
	token string
}

func newAgentClient(rawURL string, insecure bool) (*agentClient, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(rawURL), `/`))
	if err != nil || len(parsed.Host) == 0 {
		return nil, fmt.Errorf(`runner-go 管理地址无效: %s`, rawURL)
	}
	if parsed.Scheme != `https` && parsed.Scheme != `http` {
		return nil, fmt.Errorf(`runner-go 管理地址仅支持 http/https`)
	}
	base := strings.TrimRight(parsed.String(), `/`)
	if !strings.HasSuffix(base, `/api/v1`) {
		base += `/api/v1`
	}
	base += `/agent`
	client := httpx.Client(30 * time.Second)
	if insecure {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- 用户显式开启
		client = &http.Client{Timeout: 30 * time.Second, Transport: transport}
	}
	return &agentClient{base: base, http: client}, nil
}

func (c *agentClient) setToken(token string) { c.token = token }

func (c *agentClient) do(ctx context.Context, suffix string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+suffix, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	if len(c.token) != 0 {
		req.Header.Set(`Authorization`, `Bearer `+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return errUnauthorized
	}
	var item envelope
	if err := json.Unmarshal(data, &item); err != nil {
		return fmt.Errorf(`解析 runner-go 响应失败: HTTP %d`, resp.StatusCode)
	}
	if item.Code != 0 {
		return fmt.Errorf(`%s`, item.Message)
	}
	if out != nil && len(item.Data) > 0 {
		if err := json.Unmarshal(item.Data, out); err != nil {
			return fmt.Errorf(`解析 runner-go 数据失败: %w`, err)
		}
	}
	return nil
}

func (c *agentClient) register(ctx context.Context, req registerRequest) (registerResponse, error) {
	var res registerResponse
	err := c.do(ctx, `/register`, req, &res)
	return res, err
}

func (c *agentClient) heartbeat(ctx context.Context, req heartbeatRequest) (heartbeatResponse, error) {
	var res heartbeatResponse
	err := c.do(ctx, `/heartbeat`, req, &res)
	return res, err
}

func (c *agentClient) claim(ctx context.Context) (*job, error) {
	var res struct {
		Job *job `json:"job"`
	}
	if err := c.do(ctx, `/jobs/claim`, nil, &res); err != nil {
		return nil, err
	}
	return res.Job, nil
}

func (c *agentClient) postEvents(ctx context.Context, runID uint, req eventsRequest) error {
	return c.do(ctx, fmt.Sprintf(`/jobs/%d/events`, runID), req, nil)
}

func (c *agentClient) complete(ctx context.Context, runID uint, req completeRequest) error {
	return c.do(ctx, fmt.Sprintf(`/jobs/%d/complete`, runID), req, nil)
}
