// safe_entry_path.go 安全入口路径生成/规范化/重写。
package safeentry

import (
	"path"
	"strings"
	"time"
)

type SafeEntryService struct{}

// SafeEntry 安全入口服务单例
var SafeEntry = &SafeEntryService{}

// Info 返回当前安全入口配置
func (s *SafeEntryService) Info() SafeEntryInfo {
	data := currentSafeEntry()
	return SafeEntryInfo{
		Enabled:   data.Enabled,
		Path:      data.Path,
		LoginURL:  s.LoginURL(data.Path),
		UpdatedAt: data.UpdatedAt,
	}
}

// LoginURL 由路径片段拼出登录页地址（相对站点根路径）
func (s *SafeEntryService) LoginURL(entryPath string) string {
	if strings.Compare(entryPath, ``) == 0 {
		return ``
	}
	return `/` + entryPath + safeEntryRouteLogin
}

// Generate 生成新的随机路径并保存（保留当前启用状态）
func (s *SafeEntryService) Generate() (SafeEntryInfo, error) {
	return s.setPath(GenerateSafeEntryPath())
}

// SetPath 校验并设置自定义路径（用于终端重置时指定路径）
func (s *SafeEntryService) SetPath(input string) (SafeEntryInfo, error) {
	value, err := NormalizeSafeEntryPath(input)
	if err != nil {
		return SafeEntryInfo{}, err
	}
	return s.setPath(value)
}

// setPath 落库并刷新缓存
func (s *SafeEntryService) setPath(value string) (SafeEntryInfo, error) {
	safeEntryOnce.Lock()
	defer safeEntryOnce.Unlock()
	data := currentSafeEntryLocked()
	next := &safeEntryData{
		Enabled:   data.Enabled,
		Path:      value,
		UpdatedAt: nowUnixSec(),
	}
	if err := saveSafeEntryData(next); err != nil {
		return SafeEntryInfo{}, err
	}
	return s.Info(), nil
}

// SetEnabled 启用/禁用安全入口。启用时若尚无随机路径则自动生成，
// 避免出现「已启用但无路径」导致登录页无处可访问。
func (s *SafeEntryService) SetEnabled(enabled bool) (SafeEntryInfo, error) {
	safeEntryOnce.Lock()
	defer safeEntryOnce.Unlock()
	data := currentSafeEntryLocked()
	next := &safeEntryData{
		Enabled:   enabled,
		Path:      data.Path,
		UpdatedAt: nowUnixSec(),
	}
	if enabled && strings.Compare(next.Path, ``) == 0 {
		next.Path = GenerateSafeEntryPath()
	}
	if err := saveSafeEntryData(next); err != nil {
		return SafeEntryInfo{}, err
	}
	return s.Info(), nil
}

// Enabled 是否启用安全入口
func (s *SafeEntryService) Enabled() bool {
	return currentSafeEntry().Enabled
}

// Path 当前随机路径（未启用或未生成时为空）
func (s *SafeEntryService) Path() string {
	return currentSafeEntry().Path
}

// LoginEntryPath 随机路径下的登录页路径（如 /x7k2m9qd/login）；未启用时为空
func (s *SafeEntryService) LoginEntryPath() string {
	data := currentSafeEntry()
	if !data.Enabled || strings.Compare(data.Path, ``) == 0 {
		return ``
	}
	return `/` + data.Path + safeEntryRouteLogin
}

// VisibleEntryPath 当前对外可见（无需重定向即可访问）的入口基路径：/路径；未启用时为空
func (s *SafeEntryService) VisibleEntryPath() string {
	data := currentSafeEntry()
	if !data.Enabled || strings.Compare(data.Path, ``) == 0 {
		return ``
	}
	return `/` + data.Path
}

// RewritePath 判定请求路径是否需要「脱敏改写」。
//
// 启用安全入口且已生成随机路径时：
//   - `/<随机路径>` 前缀剥离，交由既有路由处理（隐藏路由）
//   - 裸 `/`、`/login`、`/setup`（含 index.html 等价形式）
//     改写为一个不可能匹配的路径，由 SPA 前端兜底渲染 404
//
// 返回值 modified 表示路径是否被改写。
func (s *SafeEntryService) RewritePath(requestPath string) (string, bool) {
	data := currentSafeEntry()
	if !data.Enabled || strings.Compare(data.Path, ``) == 0 {
		return requestPath, false
	}
	// 尚未完成初始化：根路径与安装向导保持可达，保证首次部署能进入引导页
	// 设置管理员账号密码（安全入口在安装完成后的下一次请求即恢复拦截）
	if !Installed() && isPendingInstallPath(requestPath) {
		return requestPath, false
	}
	entry := `/` + data.Path
	if strings.Compare(requestPath, entry) == 0 || strings.HasPrefix(requestPath, entry+`/`) {
		stripped := strings.TrimPrefix(requestPath, entry)
		if strings.Compare(stripped, ``) == 0 {
			stripped = `/`
		}
		return stripped, strings.Compare(stripped, requestPath) != 0
	}
	if isBlockedLoginPath(requestPath) {
		return SafeEntryNotFoundPath, true
	}
	return requestPath, false
}

// SafeEntryNotFoundPath 被隐藏的登录入口改写到该路径。
// 该路径注册了固定返回 404 的处理器（见 application/handler/frontend.go），
// 从而让「直接访问端口」得到真正的 HTTP 404，而非 SPA 兜底页。
const SafeEntryNotFoundPath = `/-/safe-entry-not-found`

// isBlockedLoginPath 是否属于「必须经随机路径访问」的入口页面
func isBlockedLoginPath(requestPath string) bool {
	if strings.Compare(requestPath, `/`) == 0 {
		return true
	}
	cleaned := path.Clean(requestPath)
	if strings.Compare(cleaned, `/`) != 0 {
		cleaned = strings.TrimSuffix(cleaned, `/`)
	}
	if strings.Compare(cleaned, `/index.html`) == 0 {
		return true
	}
	for _, route := range []string{safeEntryRouteLogin, safeEntryRouteSetup, `/index`} {
		if strings.Compare(cleaned, route) == 0 {
			return true
		}
	}
	return false
}

// nowUnixSec 当前 Unix 秒
func nowUnixSec() int64 { return time.Now().Unix() }
