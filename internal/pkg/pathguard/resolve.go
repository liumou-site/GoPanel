// resolve.go 已存在路径的真实路径解析（供写保护比较等场景复用）。
package pathguard

import "path/filepath"

// ResolveReal 解析路径中「已存在部分」的真实路径（不存在的尾段原样拼接）。
// 不做白名单判定，调用方拿到结果后自行比较；目标完全不可解析时返回错误。
func ResolveReal(abs string) (string, error) {
	abs = filepath.Clean(filepath.FromSlash(abs))
	if !filepath.IsAbs(abs) {
		real, err := filepath.Abs(abs)
		if err != nil {
			return ``, err
		}
		abs = real
	}
	return resolveExisting(abs)
}
