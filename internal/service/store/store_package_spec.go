// store_package_spec.go 原生包应用（type = package）描述的校验与规范化。
// 对应 app.toml 的 [package] 段：types 必填且仅允许 rpm / deb，
// 每个声明的格式必须有对应的 https 下载地址，未声明格式的地址同样判非法。
package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// StorePackage 规范化后的原生包应用描述。
type StorePackage struct {
	Types   []string
	Name    string
	Service string
	DebURL  string
	RPMURL  string
}

// storePackageNameRe 系统包名 / systemd 单元名的合法字符：字母数字开头，
// 仅含字母数字与 . _ + - @，禁止空白与路径分隔符（命令参数直传不经 shell）。
var storePackageNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

var storePackageServiceRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]*$`)

// storePackageURLPlaceholderRe 下载地址里允许出现的占位符（其余 ${VAR} 视为
// 未声明变量，避免安装时拼出畸形地址）。
var storePackageURLPlaceholderRe = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)\}`)

var storePackageAllowedPlaceholders = map[string]bool{
	`ARCH`:                   true,
	`RPM_ARCH`:               true,
	`STORE_APP_VERSION`:      true,
	`STORE_APP_VERSION_CORE`: true,
}

// PackageFormatDeb / PackageFormatRpm 原生包格式标识（与 [package].types 同值）。
const (
	PackageFormatDeb = `deb`
	PackageFormatRpm = `rpm`
)

// normalizeStorePackage 解析并校验 [package] 段。
func normalizeStorePackage(raw *packageRaw) (*StorePackage, error) {
	if raw == nil {
		return nil, fmt.Errorf(`应用声明了 type = "package"，但缺少 [package] 描述段`)
	}
	types, err := normalizePackageFormats(raw.Types)
	if err != nil {
		return nil, err
	}
	pkg := &StorePackage{
		Types:   types,
		Name:    strings.TrimSpace(raw.Name),
		Service: strings.TrimSpace(raw.Service),
		DebURL:  strings.TrimSpace(raw.DebURL),
		RPMURL:  strings.TrimSpace(raw.RPMURL),
	}
	if !storePackageNameRe.MatchString(pkg.Name) {
		return nil, fmt.Errorf(`[package] name=%q 非法（系统包名只允许字母数字开头与 . _ + -）`, pkg.Name)
	}
	if !storePackageServiceRe.MatchString(pkg.Service) {
		return nil, fmt.Errorf(`[package] service=%q 非法（systemd 单元名只允许字母数字开头与 . _ @ -）`, pkg.Service)
	}
	for _, format := range types {
		target := pkg.DebURL
		suffix := `.deb`
		if strings.Compare(format, PackageFormatRpm) == 0 {
			target, suffix = pkg.RPMURL, `.rpm`
		}
		if strings.Compare(target, ``) == 0 {
			return nil, fmt.Errorf(`[package] types 声明了 %s，但缺少对应的 %s_url`, format, format)
		}
		if err := validateStorePackageURL(target, suffix); err != nil {
			return nil, fmt.Errorf(`[package] %s_url: %w`, format, err)
		}
	}
	if strings.Compare(pkg.RPMURL, ``) != 0 && !packageHasFormat(types, PackageFormatRpm) {
		return nil, fmt.Errorf(`[package] 声明了 rpm_url 但 types 不含 rpm（types 必须显式声明全部支持的格式）`)
	}
	if strings.Compare(pkg.DebURL, ``) != 0 && !packageHasFormat(types, PackageFormatDeb) {
		return nil, fmt.Errorf(`[package] 声明了 deb_url 但 types 不含 deb（types 必须显式声明全部支持的格式）`)
	}
	return pkg, nil
}

// normalizePackageFormats 归一化包格式列表：仅 rpm / deb，必填、去重保序。
func normalizePackageFormats(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		format := strings.ToLower(strings.TrimSpace(item))
		if strings.Compare(format, PackageFormatDeb) != 0 && strings.Compare(format, PackageFormatRpm) != 0 {
			return nil, fmt.Errorf(`[package] types 只接受 "rpm" / "deb"，当前：%q`, item)
		}
		if seen[format] {
			continue
		}
		seen[format] = true
		out = append(out, format)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(`[package] types 必须显式声明（如 types = ["rpm", "deb"]）`)
	}
	return out, nil
}

// packageHasFormat 报告声明的类型是否包含指定格式。
func packageHasFormat(types []string, format string) bool {
	for _, item := range types {
		if strings.Compare(item, format) == 0 {
			return true
		}
	}
	return false
}

// validateStorePackageURL 校验下载地址：仅 https、后缀匹配格式、占位符白名单。
func validateStorePackageURL(raw, suffix string) error {
	if !strings.HasPrefix(strings.ToLower(raw), `https://`) {
		return fmt.Errorf(`下载地址必须是 https（当前：%s）`, raw)
	}
	if !strings.HasSuffix(strings.ToLower(raw), suffix) {
		return fmt.Errorf(`下载地址必须以 %s 结尾（当前：%s）`, suffix, raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil || strings.Compare(parsed.Host, ``) == 0 {
		return fmt.Errorf(`下载地址不是合法 URL（当前：%s）`, raw)
	}
	for _, match := range storePackageURLPlaceholderRe.FindAllStringSubmatch(raw, -1) {
		if !storePackageAllowedPlaceholders[match[1]] {
			return fmt.Errorf(`下载地址包含未声明的占位符 ${%s}（仅允许 ARCH / RPM_ARCH / STORE_APP_VERSION / STORE_APP_VERSION_CORE）`, match[1])
		}
	}
	return nil
}
