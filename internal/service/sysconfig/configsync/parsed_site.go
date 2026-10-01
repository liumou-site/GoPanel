package configsync

import (
	"strconv"
	"strings"
)

// ParsedSite 从任意配置格式（nginx / caddy1 / caddy2）解析出的一个站点（代理）定义。
//
// 这是三种配置格式的统一 DTO：解析器只负责填充本结构，导入逻辑只消费本结构。
// 历史上该结构叫 caddySite，导致 nginx 解析器也把 nginx 语义塞进 caddy 命名的结构里，
// 新增字段时必须同时改三处解析 + 一处落库；改名后语义与职责对齐。
type ParsedSite struct {
	Name     string   // 代理名称（域名 + 非根路径；无域名时回退监听端口）
	Domain   string   // 站点域名（已去掉端口，端口单独放在 Listen）
	Listen   string   // 监听端口（归一化为端口号字符串，如 "8080"）
	Path     string   // 匹配路径（默认 /）
	Upstream []string // 后端节点地址（host:port）
}

// siteAddress 拼装写回配置文件的站点地址（域名 + 非默认端口）
func (s ParsedSite) siteAddress(port int) string {
	domain := s.Domain
	if domain == `` {
		domain = `localhost`
	}
	if port > 0 && port != 80 && port != 443 {
		return domain + `:` + strconv.Itoa(port)
	}
	return domain
}

// siteName 统一的站点命名规则：
// 域名 + 非根路径；域名缺省时回退监听端口（:port），两者都没有时回退 localhost。
// nginx / caddy1 / caddy2 三套解析器共用，避免"同配置不同站点名"导致重复导出。
func siteName(host, path, listen string) string {
	name := strings.TrimSpace(host)
	if name == `` {
		if port := listenPortOf(listen); port > 0 {
			name = `:` + strconv.Itoa(port)
		} else {
			name = `localhost`
		}
	}
	if path != `` && path != `/` {
		name += path
	}
	return name
}

// splitHosts 统一的域名拆分规则：逗号/空白分隔的域名列表 → 去重后的域名切片。
// nginx 的 server_name 多域名与 caddy 同路由多 host 采用同一策略，
// 每个域名生成一个独立站点，避免多 location / 多域名站点的命名与归属不一致。
func splitHosts(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == ';'
	})
	result := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, field := range fields {
		host := strings.TrimSpace(field)
		if host == `` || host == `{` || seen[host] {
			continue
		}
		seen[host] = true
		result = append(result, host)
	}
	return result
}

// normalizeListen 将监听地址归一化为端口号字符串（`:8080` / `127.0.0.1:8080` / `8080` → `8080`）
func normalizeListen(listen string) string {
	if port := listenPortOf(listen); port > 0 {
		return strconv.Itoa(port)
	}
	return strings.TrimSpace(listen)
}
