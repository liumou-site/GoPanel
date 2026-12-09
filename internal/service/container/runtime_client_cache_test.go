// runtime_client_cache_test.go 端点解析短缓存（resolveEndpointCached）的语义单测：
// TTL 内命中（不重复解析）、ResetEndpointResolutionCache 显式失效、
// DOCKER_HOST 变化立即绕过缓存（伪引擎 t.Setenv 注入依赖这一语义）。
package container

import (
	"strings"
	"testing"
	"time"
)

// cacheStamp 读取当前缓存时间戳（零值表示缓存为空）。仅测试内省用。
func cacheStamp() time.Time {
	resolveMu.Lock()
	defer resolveMu.Unlock()
	return resolveCachedAt
}

// TestResolveEndpointCachedHitsWithinTTL 同一 DOCKER_HOST 下连续解析命中缓存：
// 第二次调用不刷新缓存时间戳（没有重新跑端点发现链）。
func TestResolveEndpointCachedHitsWithinTTL(t *testing.T) {
	ResetEndpointResolutionCache()
	t.Cleanup(ResetEndpointResolutionCache)
	const ep = `unix:///tmp/gopanel-e2e-cache-hit.sock`
	t.Setenv(`DOCKER_HOST`, ep)

	if _, _, err := resolveEndpointCached(); err != nil {
		t.Fatalf("首次解析不应报错: %v", err)
	}
	at1 := cacheStamp()
	if at1.IsZero() {
		t.Fatal("首次解析后缓存时间戳应就位")
	}
	time.Sleep(10 * time.Millisecond)
	if got, _, err := resolveEndpointCached(); err != nil || strings.Compare(got, ep) != 0 {
		t.Fatalf("缓存命中应返回同一端点: %v %s", err, got)
	}
	if at2 := cacheStamp(); !at2.Equal(at1) {
		t.Fatal("TTL 内第二次调用应命中缓存（时间戳被刷新说明重解析了）")
	}
}

// TestResolveEndpointCachedEnvChangeBypasses DOCKER_HOST 变化必须绕过缓存：
// 伪引擎单测靠 t.Setenv 注入端点，缓存若按进程缓存会把请求引到上一个引擎。
func TestResolveEndpointCachedEnvChangeBypasses(t *testing.T) {
	ResetEndpointResolutionCache()
	t.Cleanup(ResetEndpointResolutionCache)

	t.Setenv(`DOCKER_HOST`, `unix:///tmp/gopanel-e2e-cache-a.sock`)
	if got, _, err := resolveEndpointCached(); err != nil || strings.Compare(got, `unix:///tmp/gopanel-e2e-cache-a.sock`) != 0 {
		t.Fatalf("首次解析异常: %v %s", err, got)
	}

	t.Setenv(`DOCKER_HOST`, `unix:///tmp/gopanel-e2e-cache-b.sock`)
	got, _, err := resolveEndpointCached()
	if err != nil {
		t.Fatalf("换 env 后解析不应报错: %v", err)
	}
	if strings.Compare(got, `unix:///tmp/gopanel-e2e-cache-b.sock`) != 0 {
		t.Fatalf("DOCKER_HOST 变化后应重新解析，得到 %s", got)
	}
}

// TestResetEndpointResolutionCache 显式失效：时间戳清零、下次调用重新解析。
// 引擎保存钩子在保存后立即调用它，保证同步预热落到新端点。
func TestResetEndpointResolutionCache(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///tmp/gopanel-e2e-cache-reset.sock`)
	if _, _, err := resolveEndpointCached(); err != nil {
		t.Fatalf("预热解析不应报错: %v", err)
	}
	if cacheStamp().IsZero() {
		t.Fatal("解析后缓存应就位")
	}

	ResetEndpointResolutionCache()
	if stamp := cacheStamp(); !stamp.IsZero() {
		t.Fatalf("Reset 后缓存时间戳应清零，实际 %v", stamp)
	}

	const changed = `unix:///tmp/gopanel-e2e-cache-reset2.sock`
	t.Setenv(`DOCKER_HOST`, changed)
	got, _, err := resolveEndpointCached()
	if err != nil || strings.Compare(got, changed) != 0 {
		t.Fatalf("Reset 后应重新解析: %v %s", err, got)
	}
}
