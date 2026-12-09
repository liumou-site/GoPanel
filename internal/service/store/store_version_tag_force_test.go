// store_version_tag_force_test.go 版本列表缓存的手动刷新语义：
// 普通请求命中 60 秒缓存；force 与镜像源切换后的全局失效必须重新取数，
// 失败结果同样能被刷新掉（瞬时网络异常后不等待 TTL 自愈）。
package service

import (
	"fmt"
	"strings"
	"testing"
)

// stubImageTagsWithCounter 替换镜像 tag 取数入口并统计真实远端请求次数
func stubImageTagsWithCounter(t *testing.T, fn func(int) (*StoreRepoTagsResult, error)) *int {
	t.Helper()
	original := storeImageTagFetcher
	calls := new(int)
	storeImageTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		(*calls)++
		return fn(*calls)
	}
	t.Cleanup(func() {
		storeImageTagFetcher = original
		InvalidateVersionTagCache()
	})
	InvalidateVersionTagCache()
	return calls
}

func TestStoreAppVersionTagsForceRefresh(t *testing.T) {
	app, spec := versionTagApp(), versionTagSpec()
	calls := stubImageTagsWithCounter(t, func(n int) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{
			Tags: []StoreRepoTag{{Name: fmt.Sprintf(`v1.0.%d`, n)}},
		}, nil
	})

	first, err := storeAppVersionTagsCached(app, spec, ``)
	if err != nil || strings.Compare(first.Tags[0].Name, `v1.0.1`) != 0 {
		t.Fatalf("首次取数应调用远端: result=%+v err=%v", first, err)
	}
	second, err := storeAppVersionTagsCached(app, spec, ``)
	if err != nil || strings.Compare(second.Tags[0].Name, `v1.0.1`) != 0 || *calls != 1 {
		t.Fatalf("缓存有效期内不应重复请求: calls=%d result=%+v", *calls, second)
	}

	// AppRepoTags(force=true) 的清缓存动作
	clearStoreAppTagCache(app, ``)
	third, err := storeAppVersionTagsCached(app, spec, ``)
	if err != nil || strings.Compare(third.Tags[0].Name, `v1.0.2`) != 0 || *calls != 2 {
		t.Fatalf("force 清缓存后应重新取数: calls=%d result=%+v err=%v", *calls, third, err)
	}

	// 镜像源切换后的全局失效
	InvalidateVersionTagCache()
	fourth, err := storeAppVersionTagsCached(app, spec, ``)
	if err != nil || strings.Compare(fourth.Tags[0].Name, `v1.0.3`) != 0 || *calls != 3 {
		t.Fatalf("镜像源切换后应重新取数: calls=%d result=%+v err=%v", *calls, fourth, err)
	}
}

func TestStoreAppVersionTagsForceClearsFailedCache(t *testing.T) {
	app, spec := versionTagApp(), versionTagSpec()
	calls := stubImageTagsWithCounter(t, func(n int) (*StoreRepoTagsResult, error) {
		if n == 1 {
			return nil, fmt.Errorf(`瞬时网络异常`)
		}
		return &StoreRepoTagsResult{Tags: []StoreRepoTag{{Name: `v2.0.0`}}}, nil
	})

	if _, err := storeAppVersionTagsCached(app, spec, ``); err == nil {
		t.Fatal("首次失败应返回错误")
	}
	if _, err := storeAppVersionTagsCached(app, spec, ``); err == nil || *calls != 1 {
		t.Fatalf("失败结果同样缓存，TTL 内不应重试: calls=%d err=%v", *calls, err)
	}
	clearStoreAppTagCache(app, ``)
	result, err := storeAppVersionTagsCached(app, spec, ``)
	if err != nil || result == nil || strings.Compare(result.Tags[0].Name, `v2.0.0`) != 0 || *calls != 2 {
		t.Fatalf("force 应清掉失败缓存并重新取数: calls=%d result=%+v err=%v", *calls, result, err)
	}
}
