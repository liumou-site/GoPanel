// store_stats_client_test.go 商店 → 统计端的安装次数对接：HTTP 取数、缓存与排序。
//
// 统计端地址来源（statsRemote）与缓存（statsEntry）是包级全局，
// 每个用例先快照、后恢复；统计端用 httptest 假服务替代。
package service

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// statsGlobals 统计客户端全局态的快照（用例间互不污染）。
type statsGlobals struct {
	remote func() string
	entry  *statsCache
}

// takeStatsGlobals 快照全局态。
func takeStatsGlobals() statsGlobals {
	statsMu.Lock()
	defer statsMu.Unlock()
	return statsGlobals{remote: statsRemote, entry: statsEntry}
}

// restore 恢复全局态。
func (s statsGlobals) restore() {
	statsMu.Lock()
	statsRemote = s.remote
	statsEntry = s.entry
	statsMu.Unlock()
}

// statsServer 起一个假统计端（固定返回信封），返回地址与请求计数。
func statsServer(t *testing.T, body string, code int) (string, *int) {
	t.Helper()
	var mu sync.Mutex
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &count
}

// TestNormalizeStatIdents 规范化：小写、去空、去重、截断到 200。
func TestNormalizeStatIdents(t *testing.T) {
	got := normalizeStatIdents([]string{`Redis`, ` redis `, ``, `MYSQL`, strings.Repeat(`x`, 300)})
	if len(got) != 3 || strings.Compare(got[0], `redis`) != 0 || strings.Compare(got[1], `mysql`) != 0 {
		t.Fatalf("规范化结果不符: %+v", got)
	}
	// 标识集合超上限时截断到 200（与统计端接口同口径）
	many := make([]string, 0, statsMaxIdents+10)
	for i := 0; i < statsMaxIdents+10; i++ {
		many = append(many, `app`+strconv.Itoa(i))
	}
	if got := normalizeStatIdents(many); len(got) != statsMaxIdents {
		t.Fatalf("应截断到 %d 条，实际 %d", statsMaxIdents, len(got))
	}
}

// TestFetchStatsCounts 取数：信封解析 / 非 200 / 坏 JSON / 空 data。
func TestFetchStatsCounts(t *testing.T) {
	snap := takeStatsGlobals()
	defer snap.restore()

	// 正常信封
	url, _ := statsServer(t, `{"code":0,"data":{"redis":3,"mysql":1}}`, http.StatusOK)
	SetStatsRemote(func() string { return url })
	got, err := fetchStatsCounts([]string{`redis`})
	if err != nil || got[`redis`] != 3 || got[`mysql`] != 1 {
		t.Fatalf("信封解析不符: %+v err=%v", got, err)
	}

	// data 为 null → 空 map 而非错误
	url2, _ := statsServer(t, `{"code":0,"data":null}`, http.StatusOK)
	SetStatsRemote(func() string { return url2 })
	if got, err = fetchStatsCounts([]string{`redis`}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("data 为 null 应回空 map: %+v err=%v", got, err)
	}

	// 非 200
	url3, _ := statsServer(t, `boom`, http.StatusInternalServerError)
	SetStatsRemote(func() string { return url3 })
	if _, err = fetchStatsCounts([]string{`redis`}); err == nil {
		t.Fatal("非 200 应返回错误")
	}

	// 坏 JSON
	url4, _ := statsServer(t, `{not-json`, http.StatusOK)
	SetStatsRemote(func() string { return url4 })
	if _, err = fetchStatsCounts([]string{`redis`}); err == nil {
		t.Fatal("坏 JSON 应返回错误")
	}
}

// TestAppInstallCountsCaches appInstallCounts 走缓存：第二次调用不再请求统计端。
func TestAppInstallCountsCaches(t *testing.T) {
	snap := takeStatsGlobals()
	defer snap.restore()
	url, count := statsServer(t, `{"code":0,"data":{"redis":7}}`, http.StatusOK)
	SetStatsRemote(func() string { return url })

	svc := &StoreService{}
	first := svc.appInstallCounts([]string{`Redis`})
	if first[`redis`] != 7 {
		t.Fatalf("首次取数不符: %+v", first)
	}
	second := svc.appInstallCounts([]string{`redis`}) // 同一标识集合 → 命中缓存
	if second[`redis`] != 7 {
		t.Fatalf("缓存取数不符: %+v", second)
	}
	if *count != 1 {
		t.Fatalf("两次取数只应请求一次统计端，实际 %d 次", *count)
	}
}

// TestAppInstallCountsDegrades 统计端不可达：返回空 map（调用方按 0 处理），不 panic。
func TestAppInstallCountsDegrades(t *testing.T) {
	snap := takeStatsGlobals()
	defer snap.restore()
	url, _ := statsServer(t, `whatever`, http.StatusInternalServerError)
	SetStatsRemote(func() string { return url })

	svc := &StoreService{}
	got := svc.appInstallCounts([]string{`redis`})
	if got == nil || len(got) != 0 {
		t.Fatalf("降级应返回空 map: %+v", got)
	}
}

// TestAppInstallCountsEmptyIdents 空标识集合：不请求直接返回空。
func TestAppInstallCountsEmptyIdents(t *testing.T) {
	snap := takeStatsGlobals()
	defer snap.restore()
	url, count := statsServer(t, `{"code":0,"data":{"redis":1}}`, http.StatusOK)
	SetStatsRemote(func() string { return url })

	svc := &StoreService{}
	if got := svc.appInstallCounts([]string{`  `}); len(got) != 0 {
		t.Fatalf("空标识应返回空: %+v", got)
	}
	if *count != 0 {
		t.Fatalf("空标识不应发起请求，实际 %d 次", *count)
	}
}

// TestStatsCacheExpiry 缓存过期后重新视为未命中。
func TestStatsCacheExpiry(t *testing.T) {
	snap := takeStatsGlobals()
	defer snap.restore()
	writeStatsCache(`k`, map[string]int64{`redis`: 1})
	if readStatsCache(`k`) == nil {
		t.Fatal("写入后立读应命中")
	}
	// 直接把写入时间拨到过期
	statsMu.Lock()
	statsEntry.at = time.Now().Add(-statsCacheTTL - time.Second)
	statsMu.Unlock()
	if readStatsCache(`k`) != nil {
		t.Fatal("过期缓存不应命中")
	}
	// 键不同也不命中
	writeStatsCache(`k2`, map[string]int64{`redis`: 1})
	if readStatsCache(`other`) != nil {
		t.Fatal("键不同不应命中")
	}
}

// TestSortAndFillViewsByInstalls 排序稳定（同次数保序）且次数写进视图。
func TestSortAndFillViewsByInstalls(t *testing.T) {
	view := func(ident string) *StoreAppView {
		return &StoreAppView{App: &storedata.App{Ident: ident}}
	}
	views := []*StoreAppView{view(`nginx`), view(`redis`), view(`mysql`), nil}
	// 计数相同（0）时保持原顺序；nil 视图不崩
	sortViewsByInstalls(views, nil)
	views2 := []*StoreAppView{
		view(`nginx`), // 1
		view(`redis`), // 5
		view(`mysql`), // 5（与 redis 同次数，保持相对顺序）
	}
	sortViewsByInstalls(views2, map[string]int64{`redis`: 5, `mysql`: 5, `nginx`: 1})
	if strings.Compare(views2[0].Ident, `redis`) != 0 || strings.Compare(views2[1].Ident, `mysql`) != 0 || strings.Compare(views2[2].Ident, `nginx`) != 0 {
		t.Fatalf("排序结果不符: %s,%s,%s", views2[0].Ident, views2[1].Ident, views2[2].Ident)
	}
	fillViewInstalls(views2, map[string]int64{`redis`: 5, `mysql`: 5, `nginx`: 1})
	if views2[0].InstallCount != 5 || views2[2].InstallCount != 1 {
		t.Fatalf("安装次数应写入视图: %+v", views2)
	}
}
