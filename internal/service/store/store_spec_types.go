// store_spec_types.go 应用类型（顶层 type）声明的解析与规范化。
//
// 支持两种写法：单值字符串（type = "docker"）与多值数组
// （type = ["docker", "binary", "package"]）。数组写法用于同一个应用
// 同时发布多种部署形态，安装时由用户选择走哪条链路。
package service

import (
	"fmt"
	"strings"
)

// normalizeStoreTypes 规范化应用类型声明：逐项识别合法类型，去空白 / 去重 /
// 保持声明顺序；完全未声明时缺省为 docker（唯一允许缺省的字段）。
//
// 只认识 docker / binary / package；声明了不认识的取值直接报错，不做静默兜底
// ——静默兜底会让写错类型的应用被当成 docker 安装，错误被推迟到安装阶段才暴露。
func normalizeStoreTypes(raw any) ([]string, error) {
	var values []string
	switch v := raw.(type) {
	case nil:
		values = nil
	case string:
		values = []string{v}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf(`应用类型数组只能包含字符串（如 type = ["docker", "binary", "package"]）`)
			}
			values = append(values, s)
		}
	default:
		return nil, fmt.Errorf(`应用类型声明不合法（应为 "docker" / "binary" / "package" 或数组）`)
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		item := strings.ToLower(strings.TrimSpace(v))
		if !ValidStoreType(item) {
			return nil, fmt.Errorf(`应用类型 %q 不支持（仅支持 docker / binary / package）`, v)
		}
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	if len(out) == 0 {
		out = []string{StoreTypeDocker}
	}
	return out, nil
}
