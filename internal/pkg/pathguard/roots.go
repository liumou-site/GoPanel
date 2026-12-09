// roots.go 受控目录登记与解析：Dir / Configure / SetDir / Roots。
package pathguard

import (
	"strings"
	"sync"
)

var (
	mu sync.RWMutex
	// roots 白名单目录：名称 → 绝对路径（已解析符号链接，便于前缀比较）
	roots = map[string]string{}
	// cache 已解析路径缓存，避免同一路径反复 EvalSymlinks
	cache sync.Map
)

// Configure 注入默认固定目录（启动时调用一次）。
// entries = 目录名 → 路径；空路径项忽略，相对路径转为绝对路径。
func Configure(entries map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	for name, dir := range entries {
		dir = strings.TrimSpace(dir)
		if strings.Compare(dir, ``) == 0 {
			continue
		}
		roots[name] = resolveAbs(dir)
	}
	cache.Range(func(k, _ any) bool { cache.Delete(k); return true })
}

// SetDir 覆盖单个受控目录（热更新 / 测试用）。
func SetDir(name, dir string) {
	mu.Lock()
	defer mu.Unlock()
	dir = strings.TrimSpace(dir)
	if strings.Compare(dir, ``) == 0 {
		delete(roots, name)
	} else {
		roots[name] = resolveAbs(dir)
	}
	cache.Range(func(k, _ any) bool { cache.Delete(k); return true })
}

// Dir 返回受控目录的绝对路径；未注入时按可执行文件位置推导。
// 全部返回路径都来自内部派生结果，不含调用方输入的片段。
func Dir(name string) string {
	mu.RLock()
	dir, ok := roots[name]
	mu.RUnlock()
	if ok && strings.Compare(dir, ``) != 0 {
		return dir
	}
	return fallbackDir(name)
}

// Roots 返回全部受控目录（名称 → 路径副本）。
func Roots() map[string]string {
	mu.RLock()
	defer mu.RUnlock()
	out := make(map[string]string, len(roots))
	for name, dir := range roots {
		out[name] = dir
	}
	return out
}
