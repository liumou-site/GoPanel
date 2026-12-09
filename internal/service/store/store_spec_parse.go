// store_spec_parse.go 应用规格解析辅助：挂载 / 端口声明与属主校验。
// 健康检查 / 端口规范化 / 图标 / 分类 / 二进制描述见 store_spec_normalize.go。
package service

import (
	"fmt"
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
	if strings.Compare(value, ``) == 0 {
		return nil
	}
	if strings.Compare(value, strings.TrimSpace(value)) != 0 {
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
	if strings.Compare(value, ``) == 0 {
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
		if strings.Compare(host, ``) == 0 || strings.Compare(container, ``) == 0 {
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
	if strings.Compare(from, ``) == 0 {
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
	if strings.Compare(path, base) == 0 {
		return true
	}
	if strings.Compare(base, `/`) == 0 {
		return strings.HasPrefix(path, `/`)
	}
	return strings.HasPrefix(path, base+`/`)
}
