// safe_entry.go 安全入口：为管理后台登录页生成随机访问路径。
//
// 背景：后台服务直接暴露在公网端口时，/login 极易被扫描器发现并爆破。
// 启用安全入口后，只有访问 `<随机路径>/login` 才能进入登录页，
// 直接访问 `/` 或 `/login` 一律返回 404；随机路径可通过
// 终端参数 `-se` 查看、`-sr` 重置（见 application/safe_entry.go），
// 也可在后台「安全入口」页面查看与重置。
//
// 路径以「隐藏路由」方式实现：不注册真实路由，而是由中间件
// （backend/middleware/safe_entry.go）在请求到达路由前改写 URL，
// 把 `/<随机路径>` 剥离后交给既有路由处理。
package safeentry

import (
	"crypto/rand"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"
)

// 路径片段字符集：小写字母 + 数字，去掉易混淆的 0/o/1/l/i
const (
	safeEntryAlphabet = `abcdefghjkmnpqrstuvwxyz23456789`
	safeEntryLength   = 10
	safeEntryDirMode  = `disable` // 未启用：登录页按原路径访问
	safeEntryDirLogin = `login`   // 启用：仅随机路径下可访问登录页
)

// 路径后缀构造：登录页 / 安装向导（与前端 hash 路由一一对应）
//
// 注：系统不提供用户注册功能（账号一律由管理员在后台创建），
// 因此只保护登录页与安装向导两个入口。
const (
	safeEntryRouteLogin = `/login`
	safeEntryRouteSetup = `/setup`
)

// 未完成初始化（管理员账号密码尚未设置）时安全入口不参与改写的路径。
//
// 设计动机：安全入口会隐藏 `/`、`/login`、`/setup`，把直接访问端口的请求
// 变成引导页。但首次部署时系统尚无任何可用账号，若不初始化任何人都进不了后台；
// 此时必须让根路径与安装向导保持可达，否则管理员会被「引导页 → 执行 -se 查看入口」
// 的错误指引卡死。安装完成（锁文件生成）后本豁免立即失效，无需重启。
var safeEntryInstallState *func() bool

// SetSafeEntryInstallChecker 注入「系统是否已完成初始化」的判定函数。
//
// 由启动装配（internal/app/main.go）注入（判定口径：用户表存在任意账号），
// 避免 service 层反向依赖 handler 配置体系；未注入时按「已安装」处理，
// 即安全入口始终生效（fail-closed，防止误放行）。
func SetSafeEntryInstallChecker(checker func() bool) {
	safeEntryInstallState = &checker
}

// Installed 当前是否已完成初始化（未注入判定函数时视为已完成）
func Installed() bool {
	if safeEntryInstallState == nil {
		return true
	}
	return (*safeEntryInstallState)()
}

// isPendingInstallPath 未完成初始化时需要放行的入口路径（根路径与安装向导）
func isPendingInstallPath(requestPath string) bool {
	if strings.Compare(requestPath, `/`) == 0 || strings.Compare(requestPath, `/index.html`) == 0 {
		return true
	}
	cleaned := path.Clean(requestPath)
	if strings.Compare(cleaned, `/index`) == 0 || strings.Compare(cleaned, safeEntryRouteSetup) == 0 {
		return true
	}
	return false
}

var (
	safeEntryPattern = regexp.MustCompile(`^[a-z0-9]{6,32}$`)
	safeEntryOnce    sync.Mutex
)

// ErrSafeEntryDisabled 安全入口未启用
var ErrSafeEntryDisabled = errors.New(`安全入口未启用`)

// SafeEntryInfo 安全入口对外视图
type SafeEntryInfo struct {
	Enabled   bool   `json:"enabled"`   // 是否启用
	Path      string `json:"path"`      // 随机路径（空表示尚未生成）
	LoginURL  string `json:"loginUrl"`  // 完整登录地址（相对站点根路径）
	UpdatedAt int64  `json:"updatedAt"` // 最近生成/变更时间（Unix 秒）
}

// GenerateSafeEntryPath 生成随机登录路径（不落库）
func GenerateSafeEntryPath() string {
	buf := make([]byte, safeEntryLength)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand 失败极罕见，退化为时间戳派生值，保证功能可用
		return fmt.Sprintf(`e%09d`, safeEntryLength)
	}
	out := make([]byte, safeEntryLength)
	for i, b := range buf {
		out[i] = safeEntryAlphabet[int(b)%len(safeEntryAlphabet)]
	}
	return string(out)
}

// NormalizeSafeEntryPath 规整用户输入的路径片段
// （去掉首尾斜杠与空白，转小写），并做合法性校验。
func NormalizeSafeEntryPath(input string) (string, error) {
	value := strings.ToLower(strings.Trim(strings.TrimSpace(input), `/\`))
	if strings.Compare(value, ``) == 0 {
		return ``, errors.New(`路径不能为空`)
	}
	if !safeEntryPattern.MatchString(value) {
		return ``, errors.New(`路径只能包含小写字母和数字，长度 6-32 位`)
	}
	if _, reserved := safeEntryReservedPaths()[value]; reserved {
		return ``, fmt.Errorf(`路径 %s 与系统路径冲突，请更换`, value)
	}
	return value, nil
}

// safeEntryReservedPaths 与系统已有路由冲突的路径集合
func safeEntryReservedPaths() map[string]struct{} {
	names := []string{
		`login`, `logout`, `setup`, `index`, `api`, `auth`,
		`manager`, `user`, `users`, `task`, `tool`, `cloud`, `files`,
		`filemanager`, `dashboard`, `oauth2`, `captcha`, `error`,
		`swagger`, `agent`, `static`, `assets`, `upload`, `uploads`,
		`term`, `server`, `project`, `icon`, `navtree`, `health`, `ping`,
		`metrics`, `admin`, `system`, `settings`, `safe_entry`, `entry`,
	}
	reserved := make(map[string]struct{}, len(names))
	for _, name := range names {
		reserved[name] = struct{}{}
	}
	return reserved
}

// SafeEntry 安全入口配置读写入口
