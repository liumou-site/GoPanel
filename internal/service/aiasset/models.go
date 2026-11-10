package aiasset

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
)

const modelsCacheTTL = 5 * time.Minute

// FetchModels 拉取模型清单（5 分钟进程内缓存，key 由地址与密钥摘要组成）。
func (s *Service) FetchModels(r *Resolved) ([]string, error) {
	url := firstNonEmpty(r.ModelsURL, modelsURL(r.BaseURL))
	sum := sha256.Sum256([]byte(r.APIKey))
	cacheKey := url + `|` + hex.EncodeToString(sum[:8])
	s.modelsMu.Lock()
	entry, hit := s.modelsCache[cacheKey]
	s.modelsMu.Unlock()
	if hit && time.Now().Before(entry.expire) {
		return append([]string{}, entry.models...), nil
	}
	models, err := s.fetchModelsRaw(url, r)
	if err != nil {
		return nil, err
	}
	s.modelsMu.Lock()
	s.modelsCache[cacheKey] = modelCacheEntry{models: models, expire: time.Now().Add(modelsCacheTTL)}
	s.modelsMu.Unlock()
	return append([]string{}, models...), nil
}

func (s *Service) fetchModelsRaw(url string, r *Resolved) ([]string, error) {
	if !strings.HasPrefix(url, `http://`) && !strings.HasPrefix(url, `https://`) {
		return nil, fmt.Errorf(`模型清单地址未配置或格式不正确`)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	s.setAuth(req, r, ``)
	req.Header.Set(`Accept`, `application/json`)
	req.Header.Set(`User-Agent`, upstreamUserAgent)
	resp, err := (&http.Client{Timeout: healthTimeout}).Do(req)
	if err != nil {
		return nil, fmt.Errorf(`请求模型清单失败：%s`, redact(err.Error(), r.APIKey))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamBody))
	if err != nil {
		return nil, fmt.Errorf(`读取模型清单失败：%w`, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf(`模型清单接口返回 HTTP %d：%s`, resp.StatusCode,
			truncate(redact(strings.TrimSpace(string(body)), r.APIKey), 200))
	}
	parsed := &aidata.UpstreamModelsResponse{}
	if err = json.Unmarshal(body, parsed); err != nil {
		return nil, fmt.Errorf(`模型清单解析失败：%w`, err)
	}
	seen := make(map[string]bool, len(parsed.Data))
	models := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		id := strings.TrimSpace(item.ID)
		if id != `` && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf(`官方接口未返回可用模型`)
	}
	return models, nil
}
