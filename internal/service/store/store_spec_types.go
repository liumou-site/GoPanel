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
// 保持声明顺序；空声明缺省为 docker。
//
// 识别口径与旧的 normalizeStoreType 一致：只认识 docker / binary / package，
// 未知值视为 docker（而不是报错，避免新规范收紧时误伤既有无 type 声明的应用）。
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
		if strings.Compare(item, StoreTypeDocker) != 0 && strings.Compare(item, StoreTypeBinary) != 0 && strings.Compare(item, StoreTypePackage) != 0 {
			item = StoreTypeDocker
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
