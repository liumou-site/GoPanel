package aiassistant

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

const (
	modelsCacheTTL  = 5 * time.Minute
	maxModelsBody   = 1 << 20 // 1MB：/models 响应体大小上限
	maxProbeBody    = 64 << 10
	defaultTimeout  = 20 * time.Second
	streamTimeout   = 5 * time.Minute
	maxErrorMessage = 300
)

// upstreamRequest 上游 HTTP 请求参数（收成结构体，控制函数参数数量）。
type upstreamRequest struct {
	Method  string
	URL     string
	APIKey  string
	Body    []byte
	Timeout time.Duration
	Safe    bool // 用户自定义地址走 SSRF 防护客户端
}

// FetchModels 拉取服务商模型清单（5 分钟缓存，key 由 provider/地址/密钥摘要组成）。
func (s *Service) FetchModels(rc *ResolvedConfig) ([]string, error) {
	cacheKey := modelCacheKey(rc)
	s.modelsMu.Lock()
	entry, hit := s.models[cacheKey]
	s.modelsMu.Unlock()
	if hit && time.Now().Before(entry.expire) {
		return append([]string{}, entry.models...), nil
	}
	models, err := fetchModelsRaw(rc)
	if err != nil {
		return nil, err
	}
	s.modelsMu.Lock()
	s.models[cacheKey] = modelCacheEntry{models: models, expire: time.Now().Add(modelsCacheTTL)}
	s.modelsMu.Unlock()
	return append([]string{}, models...), nil
}

// refreshModels 强制请求上游并刷新缓存（测试连接使用，避免命中旧缓存误判）。
func (s *Service) refreshModels(rc *ResolvedConfig) ([]string, error) {
	models, err := fetchModelsRaw(rc)
	if err != nil {
		return nil, err
	}
	s.modelsMu.Lock()
	s.models[modelCacheKey(rc)] = modelCacheEntry{models: models, expire: time.Now().Add(modelsCacheTTL)}
	s.modelsMu.Unlock()
	return append([]string{}, models...), nil
}

// fetchModelsRaw 请求 GET {BaseURL}/models，解析 OpenAI 兼容 data[].id。
func fetchModelsRaw(rc *ResolvedConfig) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	resp, err := doUpstream(ctx, upstreamRequest{
		Method: http.MethodGet, URL: rc.BaseURL + `/models`,
		APIKey: rc.APIKey, Timeout: defaultTimeout,
		Safe: rc.Provider == aidata.ProviderCustom,
	})
	if err != nil {
		return nil, fmt.Errorf(`请求模型清单失败：%v`, err)
	}
	if resp == nil {
		return nil, fmt.Errorf(`请求模型清单失败：响应为空`)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsBody))
	if err != nil {
		return nil, fmt.Errorf(`读取模型清单失败：%v`, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, summarizeUpstream(resp.StatusCode, body, rc.APIKey)
	}
	parsed := &aidata.UpstreamModelsResponse{}
	if err = json.Unmarshal(body, parsed); err != nil {
		return nil, fmt.Errorf(`模型清单解析失败：%v`, err)
	}
	seen := make(map[string]bool, len(parsed.Data))
	models := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		id := strings.TrimSpace(item.ID)
		if strings.Compare(id, ``) != 0 && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf(`官方接口未返回可用模型`)
	}
	return models, nil
}

// Test 弹窗「测试连接」：官方核对模型是否在官方清单内；自定义地址先试 /models，
// 不可用时退回一次极短 chat/completions 探测（很多中转不提供 /models）。
func (s *Service) Test(rc *ResolvedConfig) *aidata.TestResult {
	start := time.Now()
	result := &aidata.TestResult{}
	models, err := s.refreshModels(rc)
	if err == nil {
		result.ModelCount = len(models)
		result.ModelAvailable = containsModel(models, rc.Model)
		if IsOfficial(rc.Provider) {
			result.OK = result.ModelAvailable
			result.Message = `连接成功，所选模型在官方清单中`
			if !result.OK {
				result.Message = `连接成功，但所选模型不在官方模型清单中，请重新选择`
			}
		} else {
			result.OK = true
			result.Message = `连接成功，已获取模型清单`
			if !result.ModelAvailable {
				result.Message = `连接成功；模型清单不含该名称，自定义地址仍按手填模型调用`
			}
		}
	} else if IsOfficial(rc.Provider) {
		result.Message = redact(err.Error(), rc.APIKey)
	} else if probeErr := probeChat(rc); probeErr != nil {
		result.Message = fmt.Sprintf(`模型清单不可用（%s）；对话接口探测失败：%s`,
			redact(err.Error(), rc.APIKey), redact(probeErr.Error(), rc.APIKey))
	} else {
		result.OK, result.ModelAvailable = true, true
		result.Message = `连接成功（该地址未提供模型清单，对话接口探测通过）`
	}
	result.LatencyMs = time.Since(start).Milliseconds()
	return result
}

// probeChat 用一次极短的非流式对话探测自定义地址与密钥是否可用。
func probeChat(rc *ResolvedConfig) error {
	payload := aidata.UpstreamChatRequest{
		Model: rc.Model, Stream: false, MaxTokens: 1,
		Messages: []aidata.UpstreamMessage{{Role: `user`, Content: `ping`}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	resp, err := doUpstream(ctx, upstreamRequest{
		Method: http.MethodPost, URL: rc.BaseURL + `/chat/completions`,
		APIKey: rc.APIKey, Body: body, Timeout: defaultTimeout,
		Safe: rc.Provider == aidata.ProviderCustom,
	})
	if err != nil {
		return fmt.Errorf(`请求对话接口失败：%v`, err)
	}
	if resp == nil {
		return fmt.Errorf(`请求对话接口失败：响应为空`)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil {
		return fmt.Errorf(`读取对话响应失败：%v`, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return summarizeUpstream(resp.StatusCode, raw, rc.APIKey)
	}
	return nil
}

// doUpstream 统一上游请求：仅 http(s) 地址（已由 ResolveBaseURL 校验）、带超时、
// 统一鉴权头。响应体大小由各调用方用 LimitReader 约束。
func doUpstream(ctx context.Context, req upstreamRequest) (*http.Response, error) {
	var reader io.Reader
	if len(req.Body) > 0 {
		reader = bytes.NewReader(req.Body)
	}
	// #nosec G107 -- URL 由 ResolveBaseURL 校验 scheme/host 后拼接，非用户输入直传
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, reader)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set(`Authorization`, `Bearer `+req.APIKey)
	httpReq.Header.Set(`Accept`, `application/json`)
	if len(req.Body) > 0 {
		httpReq.Header.Set(`Content-Type`, `application/json`)
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = streamTimeout
	}
	if req.Safe {
		return httpx.SafeClient(timeout).Do(httpReq)
	}
	return httpx.Client(timeout).Do(httpReq)
}

// summarizeUpstream 把上游错误转成可读摘要，并抹去任何回显的密钥。
func summarizeUpstream(status int, body []byte, key string) error {
	detail := strings.TrimSpace(string(body))
	if len(detail) > maxErrorMessage {
		detail = detail[:maxErrorMessage] + `...`
	}
	if strings.Compare(detail, ``) == 0 {
		detail = `无响应体`
	}
	return fmt.Errorf(`上游返回 HTTP %d：%s`, status, redact(detail, key))
}

// redact 抹去文本中出现的 API Key，避免把凭据带回前端与日志。
func redact(text, key string) string {
	if strings.Compare(key, ``) == 0 {
		return text
	}
	return strings.ReplaceAll(text, key, `***`)
}

func modelCacheKey(rc *ResolvedConfig) string {
	sum := sha256.Sum256([]byte(rc.APIKey))
	return string(rc.Provider) + `|` + rc.BaseURL + `|` + hex.EncodeToString(sum[:8])
}
