// store_spec_parse.go 应用规格解析辅助：挂载 / 端口 / 图标 / 分类规范化。
package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// storeOwnerNameRe 属主 / 属组英文名称的合法字符：仅字母、数字、下划线与中划线，
// 首字符不能是数字或中划线（避免与纯数字 ID、命令行选项混淆），不含任何特殊符号。
var storeOwnerNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,31}$`)

// validateStoreOwnerKey 校验 [[volumes]] 的属主 / 属组声明（uid / gid）：
// 格式二选一——纯数字 ID（无符号、非负），或英文名称（见 storeOwnerNameRe）。
// 非法的特殊符号（空格、冒号、斜杠、点、@、中文等）一律在解析时拒绝，避免后续
// 以 chown -R 等命令形式落到宿主机时产生注入等安全问题。空串表示未声明，合法。
func validateStoreOwnerKey(field, value string) error {
	if value == `` {
		return nil
	}
	if value != strings.TrimSpace(value) {
		return fmt.Errorf(`%s 不能包含空白字符`, field)
	}
	if isStoreDigits(value) {
		if _, err := strconv.Atoi(value); err != nil {
			return fmt.Errorf(`%s 的数字 ID 超出范围`, field)
		}
		return nil
	}
	if !storeOwnerNameRe.MatchString(value) {
		return fmt.Errorf(`%s 仅支持数字 ID 或英文名称：只允许字母、数字、下划线、中划线（且不能以数字 / 中划线开头），不能包含其他特殊符号`, field)
	}
	return nil
}

// isStoreDigits 判断字符串是否为纯数字（无正负号、无空白）
func isStoreDigits(value string) bool {
	if value == `` {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// storeOwnerKeyOf 把 [[volumes]] 属主 / 属组声明值（TOML 解码后）规范化为字符串：
// 整数（uid = 10001）转为十进制文本，字符串（uid = "www-data"）原样保留，
// 其余类型（布尔、小数等）直接拒绝。由此 uid / gid 对外统一以字符串承载，
// 执行时对数字 ID 与英文名称不做区分。
func storeOwnerKeyOf(field string, v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return ``, nil
	case string:
		return t, nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	case int:
		return strconv.Itoa(t), nil
	default:
		return ``, fmt.Errorf(`%s 仅支持数字或英文名称`, field)
	}
}

// normalizeMounts 规范化卷挂载列表（跳过缺项；属主 / 属组声明非法时返回错误）
func normalizeMounts(raw []mountRaw) ([]StoreMount, error) {
	out := make([]StoreMount, 0, len(raw))
	for _, m := range raw {
		host, container := strings.TrimSpace(m.Host), strings.TrimSpace(m.Container)
		if host == `` || container == `` {
			continue
		}
		uid, err := storeOwnerKeyOf(`卷挂载 `+host+` 的 uid`, m.UID)
		if err != nil {
			return nil, err
		}
		gid, err := storeOwnerKeyOf(`卷挂载 `+host+` 的 gid`, m.GID)
		if err != nil {
			return nil, err
		}
		if err := validateStoreOwnerKey(`卷挂载 `+host+` 的 uid`, uid); err != nil {
			return nil, err
		}
		if err := validateStoreOwnerKey(`卷挂载 `+host+` 的 gid`, gid); err != nil {
			return nil, err
		}
		out = append(out, StoreMount{Host: host, Container: container, ReadOnly: m.ReadOnly, UID: uid, GID: gid})
	}
	return out, nil
}

// storeHealthCheckDefaults 健康检查缺省节奏（秒）
const (
	storeHCDefaultInterval = 30
	storeHCDefaultTimeout  = 10
	storeHCDefaultRetries  = 3
)

// normalizeStoreHealthChecks 规范化健康检查声明：服务名必填；http 需要端口，
// cmd 需要命令，二者其一；节奏取值落在 1-3600 / 1-60 / 1-30 区间（越界回退缺省）。
// 端口允许 ${VAR} 形式的安装参数引用（渲染后再校验数值），此处只做非空校验。
func normalizeStoreHealthChecks(raw []healthCheckRaw) []StoreHealthCheck {
	out := make([]StoreHealthCheck, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		service := strings.TrimSpace(item.Service)
		if service == `` || seen[service] {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(item.Type))
		if typ == `` {
			typ = `http`
		}
		port := strings.TrimSpace(storeOwnerKeyOfAny(item.Port))
		hc := StoreHealthCheck{
			Service:     service,
			Type:        typ,
			Port:        port,
			Path:        strings.TrimSpace(item.Path),
			Host:        strings.TrimSpace(item.Host),
			Command:     strings.TrimSpace(item.Command),
			Interval:    clampStoreHCSeconds(item.Interval, 1, 3600, storeHCDefaultInterval),
			Timeout:     clampStoreHCSeconds(item.Timeout, 1, 60, storeHCDefaultTimeout),
			Retries:     clampStoreHCSeconds(item.Retries, 1, 30, storeHCDefaultRetries),
			StartPeriod: clampStoreHCSeconds(item.StartPeriod, 0, 3600, 0),
		}
		switch typ {
		case `cmd`:
			if hc.Command == `` {
				continue // cmd 缺命令：声明无效，丢弃
			}
		case `http`:
			if hc.Port == `` {
				continue // http 缺端口：声明无效，丢弃
			}
		default:
			continue // 未知类型：丢弃
		}
		seen[service] = true
		out = append(out, hc)
	}
	return out
}

// clampStoreHCSeconds 把秒数约束到 [min, max]，0 或越界回退缺省（def 0 表示允许 0）
func clampStoreHCSeconds(value, min, max, def int) int {
	if value <= 0 {
		return def
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// storeOwnerKeyOfAny 把 TOML 解码出的端口值（整数 / 字符串 / ${VAR} 文本）规范化为字符串
func storeOwnerKeyOfAny(v any) string {
	switch t := v.(type) {
	case nil:
		return ``
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	default:
		return fmt.Sprintf(`%v`, t)
	}
}

// normalizePorts 规范化端口列表（协议缺省 tcp；访问类型缺省 tcp）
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
		typ := strings.ToLower(strings.TrimSpace(p.Type))
		if typ == `` && proto == `udp` {
			typ = `udp` // UDP 发布端口（如 DNS）没有 Web 跳转语义
		}
		if typ != `http` && typ != `https` && typ != `udp` {
			typ = `tcp`
		}
		out = append(out, StorePort{Host: strings.TrimSpace(p.Host), Container: container, Protocol: proto, Type: typ})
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
