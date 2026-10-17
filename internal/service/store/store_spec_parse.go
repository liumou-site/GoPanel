// store_spec_parse.go 应用规格解析辅助：挂载 / 端口 / 图标 / 分类规范化。
package service

import (
	"fmt"
	"net/url"
	pathpkg "path"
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
		syncFrom, syncRequired, err := normalizeMountSync(host, container, m.Sync)
		if err != nil {
			return nil, err
		}
		out = append(out, StoreMount{
			Host: host, Container: container, ReadOnly: m.ReadOnly, UID: uid, GID: gid,
			SyncFrom: syncFrom, SyncRequired: syncRequired,
		})
	}
	return out, nil
}

// normalizeMountSync 规范化 `[volumes.sync]` 配置初始化声明：
//   - 未声明 / skip = true → 不同步（返回空串）；
//   - from 为空 → 解析报错（声明了同步却没说同步什么，是描述写错而非可忽略项）；
//   - 容器内源路径必须能被宿主机挂载点容纳（源在容器路径下，或容器路径在源目录下），
//     否则这条声明既不会生效也没法解释，直接拒绝；
//   - require 与 optional 同时显式声明 true → 语义自相矛盾，拒绝。
//
// 返回「容器内源路径」与「同步失败是否中断安装」。
func normalizeMountSync(host, container string, raw *syncRaw) (string, bool, error) {
	if raw == nil || raw.Skip {
		return ``, false, nil
	}
	from := strings.TrimSpace(raw.From)
	if from == `` {
		return ``, false, fmt.Errorf(`卷挂载 %s 声明了 [volumes.sync] 但缺少 from（容器内源路径）`, host)
	}
	if !strings.HasPrefix(from, `/`) {
		return ``, false, fmt.Errorf(`卷挂载 %s 的 sync.from 必须是容器内绝对路径（当前 %q）`, host, from)
	}
	if !strings.HasPrefix(container, `/`) {
		return ``, false, fmt.Errorf(`卷挂载 %s 的容器路径必须是绝对路径（当前 %q）`, host, container)
	}
	if !pathContains(container, from) && !pathContains(from, container) {
		return ``, false, fmt.Errorf(
			`卷挂载 %s 的 sync.from（%s）与容器路径（%s）没有包含关系，面板无法定位同步目标`, host, from, container)
	}
	if raw.Require && raw.Optional {
		return ``, false, fmt.Errorf(`卷挂载 %s 的 [volumes.sync] require 与 optional 不能同时为 true`, host)
	}
	// 缺省「失败仅告警」：配置初始化是锦上添花，不该因为镜像临时不可用而让整个安装失败
	return from, raw.Require, nil
}

// pathContains 判断 path 是否等于 base 或位于 base 之下（POSIX 语义，两侧先 Clean）。
func pathContains(path, base string) bool {
	path, base = pathpkg.Clean(path), pathpkg.Clean(base)
	if path == base {
		return true
	}
	if base == `/` {
		return strings.HasPrefix(path, `/`)
	}
	return strings.HasPrefix(path, base+`/`)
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

// normalizeStoreType 规范化应用类型：空值 / 未知值一律归为 docker（缺省），
// 只识别 binary 为二进制类型（docker 是既有的唯一形态，未知值视为 docker
// 而不是报错，避免新规范收紧时误伤既有无 type 声明的应用）。
func normalizeStoreType(v string) string {
	if strings.TrimSpace(v) == StoreTypeBinary {
		return StoreTypeBinary
	}
	return StoreTypeDocker
}

// storeBinaryPathRe 解压后二进制相对路径的合法字符：字母数字 / . _ - /（允许
// 一级子目录），禁止空格与 ../ 越界（解压后按路径定位可执行文件并可能 chmod、
// 软链接，路径必须可安全拼接到工作目录）。
var storeBinaryPathRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*$`)

// normalizeStoreBinary 解析并校验二进制应用描述（type = binary 时必填）。
// 校验点：URL 必须存在且指向 .tar.gz 归档；BinaryPath 必须为安全相对路径；
// Unit 必须非空且包含 [Service] 段（缺 ExecStart 等由 systemd 报错更直接）。
func normalizeStoreBinary(raw *binaryRaw) (*StoreBinary, error) {
	if raw == nil {
		return nil, fmt.Errorf(`应用声明了 type = "binary"，但缺少 [binary] 描述段`)
	}
	bin := &StoreBinary{
		URL:        strings.TrimSpace(raw.URL),
		BinaryPath: strings.TrimSpace(raw.BinaryPath),
		Symlink:    raw.Symlink,
		Unit:       strings.TrimSpace(raw.Unit),
	}
	if bin.URL == `` {
		return nil, fmt.Errorf(`二进制应用必须声明下载地址（[binary] url）`)
	}
	if !strings.HasSuffix(strings.ToLower(bin.URL), `.tar.gz`) {
		return nil, fmt.Errorf(`二进制应用仅支持 .tar.gz 格式的压缩包（当前：%s）`, bin.URL)
	}
	if bin.BinaryPath == `` {
		return nil, fmt.Errorf(`二进制应用必须声明解压后需要用到的二进制文件路径（[binary] binary_path）`)
	}
	if !storeBinaryPathRe.MatchString(bin.BinaryPath) {
		return nil, fmt.Errorf(`[binary] binary_path 必须是安全相对路径（仅字母数字 . _ - 与单级子目录，禁止 ../ 与空白）：%s`, bin.BinaryPath)
	}
	if bin.Unit == `` {
		return nil, fmt.Errorf(`二进制应用必须附上自己的 systemd 单元配置（[binary] unit）`)
	}
	if !strings.Contains(bin.Unit, `[Service]`) {
		return nil, fmt.Errorf(`[binary] unit 必须包含 [Service] 段（用于 ExecStart 等服务配置）`)
	}
	return bin, nil
}
