package configsync

import (
	"strings"
)

// ConfigFormat 配置文件格式
type ConfigFormat string

const (
	// FormatCaddy1 Caddy v1 的 Caddyfile
	FormatCaddy1 ConfigFormat = `caddy1`
	// FormatCaddy2 Caddy v2 的 Caddyfile
	FormatCaddy2 ConfigFormat = `caddy2`
	// FormatNginx Nginx 的 nginx.conf
	FormatNginx ConfigFormat = `nginx`
)

// DetectConfigFormat 按文件内容特征判定配置格式，无法识别时默认 caddy2。
// 判定顺序：nginx 指令关键字 → caddy2 专有语法 → caddy1 专有语法。
func DetectConfigFormat(content string) ConfigFormat {
	if looksLikeNginx(content) {
		return FormatNginx
	}
	if looksLikeCaddy2(content) {
		return FormatCaddy2
	}
	if looksLikeCaddy1(content) {
		return FormatCaddy1
	}
	return FormatCaddy2
}

// looksLikeNginx nginx 专有指令判定（这些指令不会出现在 Caddyfile 中）。
// 注意：`root`/`index`/`server` 等词在 caddy2 中同样合法，必须用
// `指令 参数;` 的分号结尾特征判定，避免把 caddy2 静态站点误判为 nginx。
func looksLikeNginx(content string) bool {
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(stripInlineComment(raw))
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		word := firstWord(line)
		switch word {
		case `http`, `upstream`, `location`, `proxy_pass`, `include`,
			`server_name`, `try_files`, `proxy_set_header`, `ssl_certificate`,
			`error_page`, `deny`, `allow`:
			return true
		case `server`, `listen`, `root`, `index`, `rewrite`, `return`, `if`:
			if strings.HasSuffix(line, `;`) || strings.HasPrefix(line, `server {`) {
				return true
			}
		}
	}
	return false
}

// looksLikeCaddy2 caddy2 专有语法判定
func looksLikeCaddy2(content string) bool {
	if strings.Contains(content, `reverse_proxy`) ||
		strings.Contains(content, `file_server`) ||
		strings.Contains(content, `{$`) {
		return true
	}
	if strings.Contains(content, "`") { // caddy2 的 heredoc 响应体
		return true
	}
	for _, line := range logicalDirectives(content) {
		switch firstWord(line) {
		case `handle`, `handle_path`, `encode`, `route`, `tls`, `bind`, `import`, `php_fastcgi`:
			return true
		}
	}
	return false
}

// looksLikeCaddy1 caddy1 专有语法判定
func looksLikeCaddy1(content string) bool {
	if strings.Contains(content, `proxy /`) || strings.Contains(content, `proxy / `) {
		return true
	}
	for _, line := range logicalDirectives(content) {
		word := firstWord(line)
		switch word {
		case `proxy`, `gzip`, `log`, `markdown`, `basicauth`, `browse`, `fastcgi`, `errors`, `timeouts`, `header`:
			return true
		}
	}
	return false
}

// logicalDirectives 逐行输出指令（去掉注释、块引号与首尾空白，跳过空行）
func logicalDirectives(content string) []string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.Compare(line, ``) == 0 || strings.HasPrefix(line, `#`) {
			continue
		}
		out = append(out, line)
	}
	return out
}

// firstWord 取一行指令的首个 token（小写化），并去掉 { 之类的块起始符号
func firstWord(line string) string {
	line = strings.TrimSpace(strings.TrimLeft(line, "{(["))
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ``
	}
	return strings.ToLower(strings.TrimRight(fields[0], "{"))
}
