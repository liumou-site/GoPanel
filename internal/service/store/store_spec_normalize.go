// store_spec_normalize.go 应用规格的规范化辅助（自 store_spec_parse.go 拆分）：
// 健康检查 / 端口 / 图标 / 分类 / 二进制描述段的校验与规范化。
package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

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
		if strings.Compare(service, ``) == 0 || seen[service] {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(item.Type))
		if strings.Compare(typ, ``) == 0 {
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
			if strings.Compare(hc.Command, ``) == 0 {
				continue // cmd 缺命令：声明无效，丢弃
			}
		case `http`:
			if strings.Compare(hc.Port, ``) == 0 {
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
		if strings.Compare(container, ``) == 0 {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(p.Protocol))
		if strings.Compare(proto, ``) == 0 {
			proto = `tcp`
		}
		typ := strings.ToLower(strings.TrimSpace(p.Type))
		if strings.Compare(typ, ``) == 0 && strings.Compare(proto, `udp`) == 0 {
			typ = `udp` // UDP 发布端口（如 DNS）没有 Web 跳转语义
		}
		if strings.Compare(typ, `http`) != 0 && strings.Compare(typ, `https`) != 0 && strings.Compare(typ, `udp`) != 0 {
			typ = `tcp`
		}
		out = append(out, StorePort{
			Host:        strings.TrimSpace(p.Host),
			Container:   container,
			Protocol:    proto,
			Type:        typ,
			Description: strings.TrimSpace(p.Description),
		})
	}
	return out
}

// faviconFromURL 从应用主页推导默认图标地址
func faviconFromURL(homepage string) string {
	u, err := url.Parse(homepage)
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return ``
	}
	return u.Scheme + `://` + u.Host + `/favicon.ico`
}

// normalizeStoreCategory 规范化分类名（空值归入「其他」）
func normalizeStoreCategory(v string) string {
	v = strings.TrimSpace(v)
	if strings.Compare(v, ``) == 0 {
		return `其他`
	}
	return v
}

// storeBinaryPathRe 解压后二进制相对路径的合法字符：字母数字 / . _ - /（允许
// 一级子目录），禁止空格与 ../ 越界（解压后按路径定位可执行文件并可能 chmod、
// 软链接，路径必须可安全拼接到工作目录）。段内 . 必须夹在合法字符之间
// （`..`、`.hidden` 等以点开头/结尾的段一律拒绝，避免路径穿越）。
var storeBinaryPathRe = regexp.MustCompile(`^[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*(?:/[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*)*$`)

// storeBinaryVersionArgRe 版本探测参数的合法字符：字母数字与 . _ + - : = /
// （`-v` / `--version` / `version` / `-version`）。不允许空白与控制字符：
// 参数按单个 token 直接传给可执行文件（不经 shell），多参数与命令拼接一律拒绝。
var storeBinaryVersionArgRe = regexp.MustCompile(`^[A-Za-z0-9._+:=\-/]+$`)

// storeBinaryVersionArgMaxLen 版本探测参数长度上限（拒绝异常超长取值）
const storeBinaryVersionArgMaxLen = 64

// normalizeStoreBinaryVersionArg 校验「当前版本输出参数」：空=不探测；
// 非空必须是单个安全 token（不含空白 / 引号 / shell 元字符），长度不超过上限。
func normalizeStoreBinaryVersionArg(raw string) (string, error) {
	arg := strings.TrimSpace(raw)
	if strings.Compare(arg, ``) == 0 {
		return ``, nil
	}
	if len(arg) > storeBinaryVersionArgMaxLen {
		return ``, fmt.Errorf(`[binary] version_arg %s 过长（最多 %d 个字符）`, arg, storeBinaryVersionArgMaxLen)
	}
	if !storeBinaryVersionArgRe.MatchString(arg) {
		return ``, fmt.Errorf(`[binary] version_arg %q 只能是单个参数（仅字母数字与 . _ + - : = /，不含空白与引号）`, raw)
	}
	return arg, nil
}

// normalizeStoreBinary 解析并校验二进制应用描述（type = binary 时必填）。
// 校验点：URL 必须存在且指向 .tar.gz 归档；BinaryPath 必须为安全相对路径；
// Unit 必须非空且包含 [Service] 段（缺 ExecStart 等由 systemd 报错更直接）；
// VersionArg 可选，非空时必须是单个安全 token。
func normalizeStoreBinary(raw *binaryRaw) (*StoreBinary, error) {
	if raw == nil {
		return nil, fmt.Errorf(`应用声明了 type = "binary"，但缺少 [binary] 描述段`)
	}
	versionArg, err := normalizeStoreBinaryVersionArg(raw.VersionArg)
	if err != nil {
		return nil, err
	}
	bin := &StoreBinary{
		URL:        strings.TrimSpace(raw.URL),
		BinaryPath: strings.TrimSpace(raw.BinaryPath),
		Symlink:    raw.Symlink,
		Unit:       strings.TrimSpace(raw.Unit),
		VersionArg: versionArg,
	}
	if strings.Compare(bin.URL, ``) == 0 {
		return nil, fmt.Errorf(`二进制应用必须声明下载地址（[binary] url）`)
	}
	if !strings.HasSuffix(strings.ToLower(bin.URL), `.tar.gz`) {
		return nil, fmt.Errorf(`二进制应用仅支持 .tar.gz 格式的压缩包（当前：%s）`, bin.URL)
	}
	if strings.Compare(bin.BinaryPath, ``) == 0 {
		return nil, fmt.Errorf(`二进制应用必须声明解压后需要用到的二进制文件路径（[binary] binary_path）`)
	}
	// ${ARCH} 占位符（按主机架构解析，见 storeBinaryResolveArch）在路径里合法：
	// 归档内容名常带架构后缀（如 PasswordReset-server-linux-${ARCH}）。校验时先
	// 把占位符折叠成一个合法的架构名片段（GOARCH 取值恒为字母数字）再跑同一套
	// 规则 —— 路径穿越（../）、空白与段首尾点的拦截能力不受影响。
	if !storeBinaryPathRe.MatchString(strings.ReplaceAll(bin.BinaryPath, `${ARCH}`, `arch`)) {
		return nil, fmt.Errorf(`[binary] binary_path 必须是安全相对路径（仅字母数字 . _ - 与单级子目录，禁止 ../ 与空白；支持 ${ARCH} 架构占位符）：%s`, bin.BinaryPath)
	}
	if strings.Compare(bin.Unit, ``) == 0 {
		return nil, fmt.Errorf(`二进制应用必须附上自己的 systemd 单元配置（[binary] unit）`)
	}
	if !strings.Contains(bin.Unit, `[Service]`) {
		return nil, fmt.Errorf(`[binary] unit 必须包含 [Service] 段（用于 ExecStart 等服务配置）`)
	}
	return bin, nil
}
