// store_spec_parse.go 应用规格解析辅助：挂载 / 端口 / 图标 / 分类规范化。
package service

import (
	"net/url"
	"strings"
)

// normalizeMounts 规范化卷挂载列表（跳过缺项）
func normalizeMounts(raw []mountRaw) []StoreMount {
	out := make([]StoreMount, 0, len(raw))
	for _, m := range raw {
		host, container := strings.TrimSpace(m.Host), strings.TrimSpace(m.Container)
		if host == `` || container == `` {
			continue
		}
		out = append(out, StoreMount{Host: host, Container: container, ReadOnly: m.ReadOnly, UID: m.UID})
	}
	return out
}

// normalizePorts 规范化端口列表（协议缺省 tcp）
func normalizePorts(raw []portRaw) []StorePort {
	out := make([]StorePort, 0, len(raw))
	for _, p := range raw {
		container := strings.TrimSpace(p.Container)
		if container == `` {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(p.Protocol))
		if proto == `` {
			proto = `tcp`
		}
		out = append(out, StorePort{Host: strings.TrimSpace(p.Host), Container: container, Protocol: proto})
	}
	return out
}

// faviconFromURL 从应用主页推导默认图标地址
func faviconFromURL(homepage string) string {
	u, err := url.Parse(homepage)
	if err != nil || u.Host == `` {
		return ``
	}
	return u.Scheme + `://` + u.Host + `/favicon.ico`
}

// normalizeStoreCategory 规范化分类名（空值归入「其他」）
func normalizeStoreCategory(v string) string {
	v = strings.TrimSpace(v)
	if v == `` {
		return `其他`
	}
	return v
}
