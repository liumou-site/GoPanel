// build_cache_test.go 构建缓存清理接口。
package container

import (
	"net/http"
	"strings"
	"testing"
)

// TestPruneBuildCacheUnusedOnly 默认清理调用 POST /build/prune，且不传 all：
// 不能把仍被构建引用的缓存一起清掉。
func TestPruneBuildCacheUnusedOnly(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`POST`, `/build/prune`, http.StatusOK, map[string]any{
		`CachesDeleted`:  []string{`cache-1`, `cache-2`},
		`SpaceReclaimed`: 4096,
	})
	s := &Service{}

	res, err := s.PruneBuildCache()
	if err != nil {
		t.Fatalf("PruneBuildCache 不应报错: %v", err)
	}
	if res == nil || res.Deleted != 2 || res.ReclaimedBytes != 4096 {
		t.Fatalf("清理结果映射异常: %+v", res)
	}
	req := f.lastRequest()
	if strings.Compare(req.Method, http.MethodPost) != 0 || strings.Compare(req.Path, `/build/prune`) != 0 {
		t.Errorf("清理请求应为 POST /build/prune，实际 %s %s", req.Method, req.Path)
	}
	if strings.Contains(req.RawQuery, `all=`) {
		t.Errorf("默认清理不该传 all（会连使用中的缓存一起删）: %s", req.RawQuery)
	}
}

// TestPruneBuildCacheFailsLoudly 引擎拒绝清理时透出底层错误，不返回伪造结果。
func TestPruneBuildCacheFailsLoudly(t *testing.T) {
	f := newFakeEngine(t)
	f.handleJSON(`POST`, `/build/prune`, http.StatusInternalServerError,
		map[string]string{`message`: `prune failed`})
	s := &Service{}

	res, err := s.PruneBuildCache()
	if err == nil {
		t.Fatal("引擎清理失败时应报错")
	}
	if res != nil {
		t.Errorf("失败时不应返回结果，实际 %+v", res)
	}
	if !strings.Contains(err.Error(), `prune failed`) {
		t.Errorf("错误应透出引擎原因，实际 %v", err)
	}
}
