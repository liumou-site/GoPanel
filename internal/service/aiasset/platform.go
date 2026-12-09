package aiasset

import (
	"encoding/json"
	"fmt"
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/util"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
)

// ListPlatforms 返回平台视图（含每个平台下的账户数）。
func (s *Service) ListPlatforms() ([]aiassetdata.PlatformView, error) {
	rows, err := s.repo.ListPlatforms()
	if err != nil {
		return nil, err
	}
	accounts, err := s.repo.ListAccounts(nil)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, a := range accounts {
		counts[a.PlatformUuid]++
	}
	views := make([]aiassetdata.PlatformView, 0, len(rows))
	for _, row := range rows {
		views = append(views, s.platformView(row, counts[row.Uuid]))
	}
	return views, nil
}

// SavePlatform 新增或编辑平台；Key 为唯一标识，内置平台允许编辑但不可改 Key。
func (s *Service) SavePlatform(req *aiassetdata.SavePlatformRequest) (*aiassetdata.PlatformView, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.Key), ``) == 0 || strings.Compare(strings.TrimSpace(req.Name), ``) == 0 {
		return nil, fmt.Errorf(`%w：平台标识与名称不能为空`, ErrInvalidInput)
	}
	item := &aiassetdata.Platform{}
	if strings.Compare(req.Uuid, ``) != 0 {
		loaded, err := s.repo.GetPlatform(req.Uuid)
		if err != nil {
			return nil, ErrNotFound
		}
		item = loaded
	}
	if item.Builtin {
		req.Key = item.Key
	}
	if existing, err := s.repo.GetPlatformByKey(req.Key); err == nil && strings.Compare(existing.Uuid, item.Uuid) != 0 {
		return nil, berrors.ErrConflict
	} else if err != nil && !isNotFound(err) {
		return nil, err
	}
	item.Key, item.Name = strings.TrimSpace(req.Key), strings.TrimSpace(req.Name)
	item.BaseURL, item.ModelsURL = strings.TrimSpace(req.BaseURL), strings.TrimSpace(req.ModelsURL)
	item.QuotaURL, item.QuotaAuthType = strings.TrimSpace(req.QuotaURL), strings.TrimSpace(req.QuotaAuthType)
	item.EnvKey, item.APIType = strings.TrimSpace(req.EnvKey), strings.TrimSpace(req.APIType)
	item.AuthMode, item.DefaultModel = strings.TrimSpace(req.AuthMode), strings.TrimSpace(req.DefaultModel)
	item.Icon, item.WebsiteURL = strings.TrimSpace(req.Icon), strings.TrimSpace(req.WebsiteURL)
	item.APIKeyURL, item.Remark = strings.TrimSpace(req.APIKeyURL), strings.TrimSpace(req.Remark)
	item.Sort = req.Sort
	// 模型清单只由官方接口同步写入：请求未带 models 字段（前端表单已不再手填）
	// 时保留库里已同步的结果，避免编辑平台配置时把清单清空。
	if req.Models != nil {
		item.Models = marshalModels(req.Models)
	}
	item.ApplyDefaults()
	if err := s.repo.SavePlatform(item); err != nil {
		return nil, err
	}
	return s.platformViewPtr(item), nil
}

// DeletePlatform 删除平台；被账户引用时拒绝。
func (s *Service) DeletePlatform(uuid string) error {
	if _, err := s.repo.GetPlatform(uuid); err != nil {
		return ErrNotFound
	}
	count, err := s.repo.CountPlatformAccounts(uuid)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf(`%w：该平台下还有 %d 个账户`, ErrInUse, count)
	}
	return s.repo.DeletePlatform(uuid)
}

// SyncModels 用指定账户的密钥实时拉取平台模型清单并回写平台。
func (s *Service) SyncModels(platformUuid, accountUuid string) ([]string, error) {
	platform, err := s.repo.GetPlatform(platformUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	resolved, err := s.Resolve(accountUuid)
	if err != nil {
		return nil, err
	}
	resolved.ModelsURL = firstNonEmpty(platform.ModelsURL, modelsURL(resolved.BaseURL))
	models, err := s.FetchModels(resolved)
	if err != nil {
		return nil, err
	}
	platform.Models = marshalModels(models)
	platform.ModelsSynced = util.ToUint(nowSeconds())
	if err = s.repo.SavePlatform(platform); err != nil {
		return nil, err
	}
	return models, nil
}

func (s *Service) platformView(row *aiassetdata.Platform, count int64) aiassetdata.PlatformView {
	view := s.platformViewPtr(row)
	view.AccountCount = count
	return *view
}

func (s *Service) platformViewPtr(row *aiassetdata.Platform) *aiassetdata.PlatformView {
	return &aiassetdata.PlatformView{
		Uuid: row.Uuid, Key: row.Key, Name: row.Name, BaseURL: row.BaseURL,
		ModelsURL: row.ModelsURL, QuotaURL: row.QuotaURL, QuotaAuthType: row.QuotaAuthType,
		EnvKey: row.EnvKey, APIType: row.APIType, AuthMode: row.AuthMode,
		DefaultModel: row.DefaultModel, Models: parseModels(row.Models), Icon: row.Icon,
		WebsiteURL: row.WebsiteURL, APIKeyURL: row.APIKeyURL, Remark: row.Remark,
		Builtin: row.Builtin, Sort: row.Sort, ModelsSynced: row.ModelsSynced,
	}
}

func parseModels(raw string) []string {
	items := []string{}
	if strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return items
	}
	if err := json.Unmarshal([]byte(raw), &items); err != nil || items == nil {
		return []string{}
	}
	return items
}

func marshalModels(items []string) string {
	seen := make(map[string]bool, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if strings.Compare(item, ``) != 0 && !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return `[]`
	}
	return string(raw)
}
