// config_path_detect.go 配置目录/站点目录的自动探测。
// 从 config_path.go 抽离以控制单文件行数。
package configpath

import (
	"os"
	"path/filepath"
	"strings"
)

// AutoDetectCandidates 返回某路径的自动探测候选（按优先级排序）。
// 相对路径基于程序工作目录解析；面板只支持宿主机部署。
//
// 注意：配置目录候选必须是「目录」（site 配置的所在目录），
// 不能使用 nginx.conf / Caddyfile 这类文件路径，否则后续扫描会被当作目录打开。
func AutoDetectCandidates(serverKind, pathKind string) []string {
	switch PathKey(serverKind, pathKind) {
	case PathKey(ServerKindNginx, PathKindConfig):
		return []string{`/etc/nginx/conf.d`, `/etc/nginx`, `/usr/local/nginx/conf`}
	case PathKey(ServerKindNginx, PathKindHTML):
		return []string{`/var/www/html`, `/usr/share/nginx/html`, `/usr/local/nginx/html`, `/www/wwwroot`}
	case PathKey(ServerKindOpenResty, PathKindConfig):
		return []string{`/usr/local/openresty/nginx/conf`, `/usr/local/openresty/nginx/conf.d`, `/etc/openresty`, `/etc/nginx`}
	case PathKey(ServerKindOpenResty, PathKindHTML):
		return []string{`/usr/local/openresty/nginx/html`, `/var/www/html`, `/www/wwwroot`}
	case PathKey(ServerKindCaddy, PathKindConfig):
		return []string{`/etc/caddy`, `/usr/local/etc/caddy`, filepath.Join(`data`, `caddy`)}
	case PathKey(ServerKindCaddy, PathKindHTML):
		return []string{`/var/www/html`, `/usr/share/caddy`, `/srv`, filepath.Join(`data`, `www`, `html`)}
	}
	// 容错：未识别的服务 + 路径组合按路径类型给出通用候选
	if strings.EqualFold(pathKind, PathKindConfig) {
		lower := strings.ToLower(strings.TrimSpace(serverKind))
		return []string{`/etc/` + lower, `/usr/local/etc/` + lower}
	}
	return []string{`/var/www/html`, `/srv`}
}

// DetectPath 自动探测单个路径：返回首个真实存在的目录候选；
// 全部候选都不存在时返回 ok=false（由调用方回退默认值）。
// 只接受目录，避免把 nginx.conf / Caddyfile 这类文件误判为配置目录。
//
// 服务以容器形态运行时（见 config_path_container.go），容器挂载映射出的
// 宿主机路径**优先**于原生候选：原生候选可能属于宿主机另一套同名服务
// （如宿主机原生 nginx 的 /etc/nginx 对 openresty 容器是错误目标）。
func DetectPath(serverKind, pathKind string) (string, bool) {
	for _, candidate := range containerDirCandidates(serverKind, pathKind) {
		if dirExists(candidate) {
			return candidate, true
		}
	}
	for _, candidate := range AutoDetectCandidates(serverKind, pathKind) {
		if dirExists(candidate) {
			return candidate, true
		}
	}
	return ``, false
}

// dirExists 路径存在且为目录
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info != nil && info.IsDir()
}

// DetectAll 探测全部路径，返回「键 → 探测命中路径」（未命中不含该键）
func DetectAll() map[string]string {
	result := map[string]string{}
	for _, serverKind := range ServerKinds() {
		for _, pathKind := range PathKinds() {
			if path, ok := DetectPath(serverKind, pathKind); ok {
				result[PathKey(serverKind, pathKind)] = path
			}
		}
	}
	return result
}
