// Package aiasset AI 平台资产业务服务：平台与账户 CRUD、连接检测、余额查询、
// 模型清单发现、批量刷新与后台巡检。跨模块共享同一进程内实例 Svc。
package aiasset

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	aiassetdata "cnb.cool/liumou178/GoPanel/internal/model/aiasset"
	aiassetrepo "cnb.cool/liumou178/GoPanel/internal/repository/aiasset"
	"cnb.cool/liumou178/GoPanel/internal/secret"
)

var (
	ErrInvalidInput = errors.New(`参数不合法`)
	ErrNotFound     = errors.New(`AI 平台资产不存在`)
	ErrKeyMissing   = errors.New(`请先填写 API Key`)
	ErrInUse        = errors.New(`资源正被引用`)
	ErrNotVerified  = errors.New(`账户尚未通过连接验证`)
)

// Resolved 一次上游调用或应用注入所需的账户参数（APIKey 为进程内明文）。
type Resolved struct {
	AccountUuid   string
	AccountName   string
	PlatformUuid  string
	PlatformKey   string
	PlatformName  string
	EnvKey        string
	BaseURL       string
	ModelsURL     string
	QuotaURL      string
	QuotaAuthType string
	AuthMode      string
	Model         string
	APIKey        string
	Verified      bool
}

type modelCacheEntry struct {
	models []string
	expire time.Time
}

// Service 资产服务（模型清单缓存与巡检闸门为进程内状态）。
type Service struct {
	repo        *aiassetrepo.Repo
	modelsMu    sync.Mutex
	modelsCache map[string]modelCacheEntry
	sweepOnce   *atomic.Bool
	loopOnce    sync.Once
}

// Svc 全局共享实例：路由、助手与商店安装必须复用同一份缓存与巡检状态。
var Svc = NewService()

// NewService 创建资产服务实例。
func NewService() *Service {
	return &Service{
		repo: aiassetrepo.New(), modelsCache: make(map[string]modelCacheEntry),
		sweepOnce: new(atomic.Bool),
	}
}

// EnsureBuiltins 幂等初始化内置平台（不覆盖用户已编辑的内容），并清理历史遗留的
// 预置模型清单：早期版本把清单写死在代码里并随初始化落库，现存记录里凡是
// 「从未同步过官方接口」（ModelsSynced=0）的那份都要清空 —— 可用模型只认
// ModelsURL 指向的官方 /models 结果，已同步过的记录保持不动。
func (s *Service) EnsureBuiltins() error {
	if err := s.repo.EnsureBuiltins(aiassetdata.BuiltinPlatforms()); err != nil {
		return err
	}
	platforms, err := s.repo.ListPlatforms()
	if err != nil {
		return err
	}
	for _, p := range platforms {
		if p.ModelsSynced != 0 || strings.Compare(p.Models, ``) == 0 || strings.Compare(p.Models, `[]`) == 0 {
			continue
		}
		p.Models = `[]`
		if err = s.repo.SavePlatform(p); err != nil {
			return err
		}
	}
	return nil
}

// GetAccount 取账户实体（内部使用）。
func (s *Service) GetAccount(uuid string) (*aiassetdata.Account, error) {
	return s.repo.GetAccount(uuid)
}

// GetPlatform 取平台实体（内部使用）。
func (s *Service) GetPlatform(uuid string) (*aiassetdata.Platform, error) {
	return s.repo.GetPlatform(uuid)
}

// Resolve 按账户 UUID 解析出可用参数，并解密 API Key。
func (s *Service) Resolve(uuid string) (*Resolved, error) {
	account, err := s.repo.GetAccount(uuid)
	if err != nil {
		return nil, ErrNotFound
	}
	platform, err := s.repo.GetPlatform(account.PlatformUuid)
	if err != nil {
		return nil, ErrNotFound
	}
	key, err := secret.Decrypt(account.APIKey, secret.ContextAIAssistantCredential)
	if err != nil {
		return nil, errors.New(`API Key 无法解密，请重新保存账户`)
	}
	return s.resolved(account, platform, key), nil
}

func (s *Service) resolved(a *aiassetdata.Account, p *aiassetdata.Platform, key string) *Resolved {
	base := firstNonEmpty(a.BaseURL, p.BaseURL)
	quota := firstNonEmpty(a.QuotaURL, p.QuotaURL)
	return &Resolved{
		AccountUuid: a.Uuid, AccountName: a.Name, PlatformUuid: p.Uuid,
		PlatformKey: p.Key, PlatformName: p.Name, EnvKey: p.EnvKey,
		BaseURL: strings.TrimRight(base, `/`), ModelsURL: p.ModelsURL,
		QuotaURL: quota, QuotaAuthType: p.QuotaAuthType, AuthMode: p.AuthMode,
		Model: firstNonEmpty(a.Model, p.DefaultModel), APIKey: key, Verified: a.Verified,
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); strings.Compare(v, ``) != 0 {
			return v
		}
	}
	return ``
}

func maskKey(plain string) string {
	value := strings.TrimSpace(plain)
	if strings.Compare(value, ``) == 0 {
		return ``
	}
	tail := value
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return `sk-****` + tail
}

func redact(text, key string) string {
	if strings.Compare(key, ``) == 0 {
		return text
	}
	return strings.ReplaceAll(text, key, `***`)
}
