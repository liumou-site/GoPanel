// config_path.go 服务配置目录与站点目录的路径解析。
//
// 业务上需要同时支持 nginx 与 caddy 两套服务，每套服务既有「配置目录」也有
// 「站点(html)目录」。路径取值遵循三层优先级：
//
//	自定义配置（面板设置，落库 gopanel_kv） > 自动探测（存在即采用） > 内置默认值
//
// 自动探测只认「真实存在」的候选路径，全部候选都不存在时回退内置默认值
// （默认值不要求存在，保证首次部署仍可正常返回）。
package configpath

import (
	"os"
	"path/filepath"
	"strings"

	configpathdata "cnb.cool/liumou178/GoPanel/internal/model/configpath"
)

// 服务类型
const (
	ServerKindNginx     = `nginx`
	ServerKindOpenResty = `openresty`
	ServerKindCaddy     = `caddy`
)

// nginxFamily nginx 系服务（配置语法一致，渲染/解析共用同一套实现）
var nginxFamily = map[string]struct{}{
	ServerKindNginx:     {},
	ServerKindOpenResty: {},
}

// isNginxFamily 是否为 nginx 系服务（nginx / openresty）
func isNginxFamily(serverKind string) bool {
	_, ok := nginxFamily[strings.ToLower(strings.TrimSpace(serverKind))]
	return ok
}

// 路径类型
const (
	PathKindConfig = `config` // 配置目录（nginx.conf / Caddyfile 所在目录）
	PathKindHTML   = `html`   // 站点目录（静态资源 / 默认站点根目录）
)

// 生效来源
const (
	sourceCustom  = `custom`  // 面板自定义配置
	sourceAuto    = `auto`    // 自动探测（路径真实存在）
	sourceDefault = `default` // 内置默认值
)

const (
	configPathKVKey  = `system.config_path`
	configPathKVType = `system`
)

// ConfigPathRequestPaths 返回请求体中的「键 → 路径」映射（空值表示取消自定义）。
// 请求体与结果结构见 backend/model/config_path.go。
func ConfigPathRequestPaths(r configpathdata.SaveRequest) map[string]string {
	return map[string]string{
		PathKey(ServerKindNginx, PathKindConfig):     r.NginxConfig,
		PathKey(ServerKindNginx, PathKindHTML):       r.NginxHTML,
		PathKey(ServerKindOpenResty, PathKindConfig): r.OpenRestyConfig,
		PathKey(ServerKindOpenResty, PathKindHTML):   r.OpenRestyHTML,
		PathKey(ServerKindCaddy, PathKindConfig):     r.CaddyConfig,
		PathKey(ServerKindCaddy, PathKindHTML):       r.CaddyHTML,
	}
}

// PathKey 生成路径配置键，如 PathKey("nginx", PathKindConfig) => "nginx.config"
func PathKey(serverKind, pathKind string) string {
	return strings.ToLower(strings.TrimSpace(serverKind)) + `.` + strings.ToLower(strings.TrimSpace(pathKind))
}

// ServerKinds 受支持的服务类型
func ServerKinds() []string {
	return []string{ServerKindNginx, ServerKindOpenResty, ServerKindCaddy}
}

// PathKinds 受支持的路径类型
func PathKinds() []string { return []string{PathKindConfig, PathKindHTML} }

// defaultPaths 内置默认路径（回退值，不要求存在）
func defaultPaths() map[string]string {
	return map[string]string{
		PathKey(ServerKindNginx, PathKindConfig):     `/etc/nginx`,
		PathKey(ServerKindNginx, PathKindHTML):       `/var/www/html`,
		PathKey(ServerKindOpenResty, PathKindConfig): `/usr/local/openresty/nginx/conf`,
		PathKey(ServerKindOpenResty, PathKindHTML):   `/usr/local/openresty/nginx/html`,
		PathKey(ServerKindCaddy, PathKindConfig):     `/etc/caddy`,
		PathKey(ServerKindCaddy, PathKindHTML):       `/var/www/html`,
	}
}

// LocalConfigDir 面板托管的本地配置文件目录（相对工作目录）。
// 自定义了 caddy 配置目录时以其为准，否则回退 data/caddy
// （该目录是面板自身的同步目录，不属于系统 caddy 安装目录）。
func LocalConfigDir() string {
	if custom := CustomPath(ServerKindCaddy, PathKindConfig); strings.Compare(custom, ``) != 0 {
		return custom
	}
	return filepath.Join(`data`, `caddy`)
}

// EffectiveConfigDir 解析一份配置文件应写入的目录。
// serverKind 为 nginx / openresty / caddy 时取该服务的生效配置目录；
// 未给出（或无法识别）时按文件名特征归类（*.conf → nginx，其余 → caddy）。
func EffectiveConfigDir(serverKind, fileName string) string {
	kind := strings.ToLower(strings.TrimSpace(serverKind))
	if !isNginxFamily(kind) && !strings.EqualFold(kind, ServerKindCaddy) {
		kind = classifyByFileName(fileName)
	}
	switch kind {
	case ServerKindOpenResty:
		return EffectivePaths().OpenResty.ConfigDir
	case ServerKindCaddy:
		return EffectivePaths().Caddy.ConfigDir
	}
	return EffectivePaths().Nginx.ConfigDir
}

// classifyByFileName 按文件名特征推断服务类型：nginx 配置多为 .conf，
// caddy 配置为 Caddyfile / *.caddyfile / *.caddy
func classifyByFileName(fileName string) string {
	lower := strings.ToLower(strings.TrimSpace(fileName))
	if strings.HasSuffix(lower, `.conf`) {
		return ServerKindNginx
	}
	return ServerKindCaddy
}

// 自动探测相关实现见 config_path_detect.go
// （AutoDetectCandidates / DetectPath / DetectAll）。

// 生效路径解析见 config_path_effective.go
// （ReservePath / CustomPath / EffectivePaths）。

// SaveConfigPaths 保存自定义路径（空值表示取消该项自定义，回退自动探测/默认值）
func SaveConfigPaths(paths map[string]string, autoDetect *bool) error {
	data := loadConfigPathData()
	if data == nil {
		data = &configPathData{Paths: map[string]string{}}
	}
	if data.Paths == nil {
		data.Paths = map[string]string{}
	}
	next := &configPathData{Paths: map[string]string{}, Detect: data.Detect}
	for key, value := range data.Paths {
		next.Paths[key] = value
	}
	known := defaultPaths()
	for key, value := range paths {
		normalized := strings.ToLower(strings.TrimSpace(key))
		if _, ok := known[normalized]; !ok {
			continue // 忽略未知键，避免脏数据污染配置
		}
		trimmed := strings.TrimSpace(value)
		if strings.Compare(trimmed, ``) == 0 {
			delete(next.Paths, normalized)
			continue
		}
		next.Paths[normalized] = filepath.Clean(trimmed)
	}
	if autoDetect != nil {
		next.Detect = *autoDetect
	}
	return saveConfigPathData(next)
}

// ResetConfigPaths 清空全部自定义路径，恢复自动探测 + 内置默认值
func ResetConfigPaths() error {
	return saveConfigPathData(&configPathData{Paths: map[string]string{}, Detect: true})
}

// EnsureDir 确保目录存在（自定义路径需要时可自动创建）
func EnsureDir(dir string) error {
	if strings.Compare(strings.TrimSpace(dir), ``) == 0 {
		return nil
	}
	return os.MkdirAll(dir, 0o750)
}

// pathExists 判断路径是否存在（配置文件候选既可能是文件也可能是目录）
func PathExists(path string) bool {
	if strings.Compare(strings.TrimSpace(path), ``) == 0 {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// 内存缓存与 KV 持久化实现见 config_path_store.go
// （configPathData / loadConfigPathData / saveConfigPathData / ResetConfigPathCache）。
