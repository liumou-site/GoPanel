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

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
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

// ProbeModels 用「平台配置 + 调用方现场给的密钥」实时拉取官方 /models 清单。
//
// 只读：既不回写平台记录也不要求账户已验证 —— 账户表单填模型时要能在保存前
// 拿到候选（此时库里还没有这个密钥）。APIKey 留空但给了 AccountUuid 时，复用
// 该账户已保存的密钥（编辑态不用重填密钥也能刷新候选）。
func (s *Service) ProbeModels(platformUuid string, req *aiassetdata.ProbeModelsRequest) ([]string, error) {
	platform, err := s.repo.GetPlatform(platformUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	if req == nil {
		req = &aiassetdata.ProbeModelsRequest{}
	}
	key := strings.TrimSpace(req.APIKey)
	base := firstNonEmpty(req.BaseURL, platform.BaseURL)
	modelsURLValue := platform.ModelsURL
	if strings.Compare(key, ``) == 0 && strings.Compare(strings.TrimSpace(req.AccountUuid), ``) != 0 {
		resolved, rerr := s.Resolve(strings.TrimSpace(req.AccountUuid))
		if rerr != nil {
			return nil, rerr
		}
		if strings.Compare(resolved.PlatformUuid, platform.Uuid) != 0 {
			return nil, fmt.Errorf(`%w：该账户不属于当前平台`, ErrInvalidInput)
		}
		key, base = resolved.APIKey, firstNonEmpty(req.BaseURL, resolved.BaseURL)
		modelsURLValue = firstNonEmpty(platform.ModelsURL, resolved.ModelsURL)
	}
	if strings.Compare(key, ``) == 0 {
		return nil, ErrKeyMissing
	}
	return s.FetchModels(&Resolved{
		PlatformUuid: platform.Uuid, PlatformKey: platform.Key, PlatformName: platform.Name,
		BaseURL: strings.TrimRight(base, `/`), ModelsURL: modelsURLValue,
		AuthMode: platform.AuthMode, APIKey: key,
	})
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
	resp, err := httpx.Client(healthTimeout).Do(req)
	if err != nil || resp == nil {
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
