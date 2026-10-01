// Package dnslink dns-go 联动客户端：经 API Key 调用外部 dns-go 服务的域名解析记录 API。
//
// 参考实现：dns-go 项目（cnb.cool/liumou_site/dns-go）backend/：
//   - 鉴权：请求头 X-API-Key（dns-go middleware.handleApiKeyAuth；
//     API Key 由 dns-go「API Key 管理」签发，摘要落库，支持 IP 白名单与启停）；
//   - 灵活查询：GET {base}/api/domain/records/flexible（page/page_size/host/types[]/host_fuzzy）
//   - 新增记录：POST {base}/api/domain/record（domain_id/host/type/value/ttl/status/remark）
//   - 更新记录：PUT {base}/api/domain/record/:id（字段可选，value/ttl 为主）
//   - 响应信封：{success, code, message, data}（pkg.Response）
//
// 配置（环境变量，与 upgrade 模块同模式，不进 config.toml）：
//
//	GOPANEL_DNSGO_BASE_URL  dns-go 服务地址（如 http://127.0.0.1:8555），留空 = 未启用联动
//	GOPANEL_DNSGO_API_KEY   dns-go 签发的 API Key
//
// 数据结构统一定义在 internal/model/dnslink（四文件分块），本包只做协议适配。
package dnslink

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	dnslinkdata "cnb.cool/liumou.site/GoPanel/internal/model/dnslink"
)

// 环境变量（统一 GOPANEL_ 前缀）
const (
	envBaseURL = `GOPANEL_DNSGO_BASE_URL`
	envAPIKey  = `GOPANEL_DNSGO_API_KEY`
	// requestTimeout 单次请求超时（联动为内网/同机服务，短超时快速失败）
	requestTimeout = 10 * time.Second
)

// Service dns-go 联动服务（无状态，仅持有配置与 HTTP 客户端）。
type Service struct {
	baseURL string       // dns-go 服务地址（无尾斜杠；空 = 未配置）
	apiKey  string       // API Key（明文仅保存在内存，不回传）
	client  *http.Client // HTTP 客户端（带请求超时）
}

// New 创建联动服务（从环境变量装载配置）。
func New() *Service {
	return &Service{
		baseURL: strings.TrimRight(strings.TrimSpace(os.Getenv(envBaseURL)), `/`),
		apiKey:  strings.TrimSpace(os.Getenv(envAPIKey)),
		client:  &http.Client{Timeout: requestTimeout},
	}
}

// Configured 是否已配置联动（地址与密钥齐备）。
func (s *Service) Configured() bool {
	return s.baseURL != `` && s.apiKey != ``
}

// Info 联动配置概览：地址、是否可用、密钥打码形式（不泄露完整密钥）。
func (s *Service) Info() (baseURL string, configured bool, keyMasked string) {
	return s.baseURL, s.Configured(), maskKey(s.apiKey)
}

// maskKey 密钥打码：保留前 4 后 4 位（不足 12 位整体打码）。
func maskKey(key string) string {
	switch {
	case key == ``:
		return ``
	case len(key) < 12:
		return strings.Repeat(`*`, len(key))
	}
	return key[:4] + strings.Repeat(`*`, len(key)-8) + key[len(key)-4:]
}

// Records 查询解析记录：host 模糊匹配、recordType 精确过滤，分页返回。
func (s *Service) Records(host, recordType string, page, pageSize int) ([]*dnslinkdata.Record, int64, error) {
	if !s.Configured() {
		return nil, 0, fmt.Errorf(`dns-go 联动未配置`)
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	v := url.Values{}
	v.Set(`page`, fmt.Sprintf(`%d`, page))
	v.Set(`page_size`, fmt.Sprintf(`%d`, pageSize))
	if host = strings.TrimSpace(host); host != `` {
		v.Set(`host`, host)
		v.Set(`host_fuzzy`, `true`)
	}
	if recordType = strings.TrimSpace(recordType); recordType != `` {
		v[`types[]`] = []string{recordType}
	}
	var list dnslinkdata.RecordList
	if err := s.call(http.MethodGet, `/api/domain/records/flexible?`+v.Encode(), nil, &list); err != nil {
		return nil, 0, err
	}
	records := make([]*dnslinkdata.Record, 0, len(list.Items))
	for _, item := range list.Items {
		if item == nil {
			continue
		}
		records = append(records, item)
	}
	return records, list.Total, nil
}

// AddRecord 新增解析记录（校验规则由 dns-go 侧执行，错误消息原样透出）。
func (s *Service) AddRecord(req dnslinkdata.RecordAddRequest) error {
	if !s.Configured() {
		return fmt.Errorf(`dns-go 联动未配置`)
	}
	if req.DomainID == 0 {
		return fmt.Errorf(`域名 ID 不能为空`)
	}
	if req.TTL < 1 {
		req.TTL = 600
	}
	if req.Status == `` {
		req.Status = `active`
	}
	req.Host = strings.TrimSpace(req.Host)
	req.Type = strings.ToUpper(strings.TrimSpace(req.Type))
	req.Value = strings.TrimSpace(req.Value)
	return s.call(http.MethodPost, `/api/domain/record`, req, nil)
}

// EditRecord 更新解析记录的记录值与 TTL（dns-go 更新接口字段均可选，仅覆盖显式传入项）。
func (s *Service) EditRecord(id uint, value string, ttl int) error {
	if !s.Configured() {
		return fmt.Errorf(`dns-go 联动未配置`)
	}
	if id == 0 {
		return fmt.Errorf(`解析记录 ID 不能为空`)
	}
	body := dnslinkdata.RecordEditRequest{}
	if value = strings.TrimSpace(value); value != `` {
		body.Value = value
	}
	if ttl > 0 {
		body.TTL = ttl
	}
	return s.call(http.MethodPut, fmt.Sprintf(`/api/domain/record/%d`, id), body, nil)
}

// call 调用 dns-go API：携带 X-API-Key，解析统一信封；
// 非 2xx 或 success=false 时返回其 message（便于直接展示给用户）。
func (s *Service) call(method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf(`编码请求失败: %w`, err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, s.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf(`构建请求失败: %w`, err)
	}
	req.Header.Set(`X-API-Key`, s.apiKey)
	if body != nil {
		req.Header.Set(`Content-Type`, `application/json`)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf(`请求 dns-go 服务失败: %w`, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf(`读取 dns-go 响应失败: %w`, err)
	}
	var envelope dnslinkdata.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf(`dns-go 服务返回 HTTP %d（响应不是有效 JSON）`, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || !envelope.Success {
		if envelope.Message != `` {
			return fmt.Errorf(`dns-go 服务返回错误：%s`, envelope.Message)
		}
		return fmt.Errorf(`dns-go 服务返回 HTTP %d`, resp.StatusCode)
	}
	if out != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf(`解析 dns-go 响应数据失败: %w`, err)
		}
	}
	return nil
}
