// store_app_tag_snapshot_test.go 版本 tag 快照（store_app_tag）回归：
// 安装向导读本地快照、失败保留旧列表、描述变化后快照失效、每日任务挑到期应用。
package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	storeapprepo "cnb.cool/liumou178/GoPanel/internal/repository/storeapp"
)

// newAppTagTestApp 落库一个 Docker 应用并返回带 ID 的记录。
func newAppTagTestApp(t *testing.T, ident, spec string) *storedata.App {
	t.Helper()
	app := &storedata.App{RepoKey: `test-repo`, Ident: ident, Name: ident, Type: StoreTypeDocker, Spec: spec}
	if err := storeapprepo.New().Upsert(app); err != nil {
		t.Fatalf("写入应用失败: %v", err)
	}
	repoKey := `test-repo`
	got, err := storeapprepo.New().GetBy(&storedata.AppQueryRequest{RepoKey: &repoKey, Ident: &ident})
	if err != nil {
		t.Fatalf("查询应用失败: %v", err)
	}
	return got
}

// testDockerSpec 一个最小可解析的 Docker 应用描述
func testDockerSpec(image string) string {
	return "schema = \"gopanel.store/v1\"\nident = \"demo\"\nname = \"Demo\"\nversion = \"1.0.0\"\ntype = \"docker\"\n" +
		"[[channels]]\nname = \"stable\"\nimage = \"" + image + "\"\ndefault = true\n"
}

// TestStoreAppTagSnapshotRoundTrip 成功同步落库后可读回：全量 tags + 最后更新时间。
func TestStoreAppTagSnapshotRoundTrip(t *testing.T) {
	setupImageTagSyncEnv(t)
	limitFix(t, 3)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))

	result := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `1.30`}, {Name: `1.31`}, {Name: `1.29`}, {Name: `latest`}})
	snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, result, nil)
	if snapshot == nil {
		t.Fatal("快照应落库成功")
	}
	if snapshot.TagCount != 4 || snapshot.SyncedAt == 0 {
		t.Fatalf("快照应保存全量 tag：%+v", snapshot)
	}
	got := storeAppTagSnapshotGet(app, StoreTypeDocker)
	if got == nil || strings.Compare(got.Platform, `registry`) != 0 || strings.Compare(got.Source, storeTagSourceRegistry) != 0 {
		t.Fatalf("快照读回不符: %+v", got)
	}
	view := storeAppTagSnapshotView(got)
	// 商店设置只限制版本条数；latest 固定保留，故为 3 个版本 + latest
	if len(view.Tags) != 4 || strings.Compare(view.Tags[0].Name, `1.31`) != 0 || strings.Compare(view.Tags[3].Name, `latest`) != 0 {
		t.Fatalf("展示应按商店设置截断且保留 latest: %+v", view.Tags)
	}
	if view.UpdatedAt != int64(got.SyncedAt) {
		t.Fatalf("最后更新时间应透出: %d != %d", view.UpdatedAt, got.SyncedAt)
	}
}

// TestStoreAppTagSnapshotKeepsOldTagsOnFailure 取数失败不丢旧列表：tags /
// 成功时间保留，只更新尝试时间与失败原因。
func TestStoreAppTagSnapshotKeepsOldTagsOnFailure(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))

	ok := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `1.31`}})
	first := storeAppTagSnapshotSave(app, StoreTypeDocker, ok, nil)
	if first == nil {
		t.Fatal("首次快照应成功")
	}
	failed := storeAppTagSnapshotSave(app, StoreTypeDocker, nil, errors.New(`镜像仓库接口返回 HTTP 500`))
	if failed == nil {
		t.Fatal("失败也应写出快照（记录尝试时间）")
	}
	if failed.TagCount != 1 || failed.SyncedAt != first.SyncedAt {
		t.Fatalf("失败不应清空旧 tag 列表: %+v", failed)
	}
	if strings.Compare(failed.Warning, ``) == 0 || failed.AttemptAt < first.AttemptAt {
		t.Fatalf("失败应记录原因与尝试时间: %+v", failed)
	}
}

// TestAppRepoTagsPrefersSnapshot 本地快照有效时不再请求远端（安装向导不再
// 每次进页面都等一次镜像站 / Git 平台请求）。
func TestAppRepoTagsPrefersSnapshot(t *testing.T) {
	setupImageTagSyncEnv(t)
	limitFix(t, 10)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))

	original := storeImageTagFetcher
	t.Cleanup(func() { storeImageTagFetcher = original })
	calls := 0
	storeImageTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		calls++
		return newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
			[]StoreRepoTag{{Name: `1.31`}, {Name: `1.30`}}), nil
	}

	first, err := (&StoreService{}).AppRepoTags(app.Id, false)
	if err != nil || first == nil || len(first.Tags) != 3 || strings.Compare(first.Tags[2].Name, `latest`) != 0 {
		t.Fatalf("首次应实时取数（含 latest）: result=%+v err=%v", first, err)
	}
	if calls != 1 {
		t.Fatalf("首次应请求远端 1 次，实际 %d", calls)
	}
	second, err := (&StoreService{}).AppRepoTags(app.Id, false)
	if err != nil || second == nil || len(second.Tags) != 3 || strings.Compare(second.Tags[2].Name, `latest`) != 0 {
		t.Fatalf("第二次应读快照（含 latest）: result=%+v err=%v", second, err)
	}
	if calls != 1 {
		t.Fatalf("快照有效时不应再请求远端，实际 %d 次", calls)
	}

	// 用户点「刷新版本」：绕过快照重新取数
	if _, err := (&StoreService{}).AppRepoTags(app.Id, true); err != nil {
		t.Fatalf("强制刷新失败: %v", err)
	}
	if calls != 2 {
		t.Fatalf("force 应重新取数，实际 %d 次", calls)
	}
}

// TestStoreAppTagSnapshotFreshBySpec app 描述（镜像）变化后快照失效，必须重新取数。
func TestStoreAppTagSnapshotFreshBySpec(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))
	ok := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `1.31`}})
	snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, ok, nil)
	if !storeAppTagSnapshotFresh(snapshot, app, time.Now()) {
		t.Fatal("同一描述的快照应视为有效")
	}
	changed := *app
	changed.Spec = testDockerSpec(`nginx:1.32`)
	if storeAppTagSnapshotFresh(snapshot, &changed, time.Now()) {
		t.Fatal("描述变化后快照应失效")
	}
	// 超过同步周期也失效
	if storeAppTagSnapshotFresh(snapshot, app, time.Now().Add(StoreAppTagSyncInterval+time.Minute)) {
		t.Fatal("超过同步周期应失效")
	}
}

// TestStoreAppTagDueApps 每日任务挑到期应用：无快照 / 描述变化算到期，新鲜快照跳过。
func TestStoreAppTagDueApps(t *testing.T) {
	setupImageTagSyncEnv(t)
	fresh := newAppTagTestApp(t, `fresh`, testDockerSpec(`nginx:1.31`))
	stale := newAppTagTestApp(t, `stale`, testDockerSpec(`redis:8.2`))
	missing := newAppTagTestApp(t, `missing`, testDockerSpec(`mysql:8.4`))

	ok := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `1.31`}})
	storeAppTagSnapshotSave(fresh, StoreTypeDocker, ok, nil)
	storeAppTagSnapshotSave(stale, StoreTypeDocker, ok, nil)

	due, staleCount := storeAppTagDueApps([]*storedata.App{fresh, stale, missing}, time.Now())
	if len(due) != 1 || strings.Compare(due[0].Ident, `missing`) != 0 {
		t.Fatalf("只有无快照的应用应到期，实际 %+v", due)
	}
	if staleCount != 0 {
		t.Fatalf("新鲜快照不应计为过期，实际 %d", staleCount)
	}

	// 快照过期：重新到期并计入 stale
	later := time.Now().Add(StoreAppTagSyncInterval + time.Minute)
	due, staleCount = storeAppTagDueApps([]*storedata.App{fresh, stale, missing}, later)
	if len(due) != 3 || staleCount != 2 {
		t.Fatalf("过期快照应到期并计数：due=%d stale=%d", len(due), staleCount)
	}
}

// limitFix 固定商店设置的展示数量（单测不触碰 KV）。
func limitFix(t *testing.T, limit int) {
	t.Helper()
	original := storeVersionTagLimit
	storeVersionTagLimit = func() int { return limit }
	t.Cleanup(func() { storeVersionTagLimit = original })
}

// TestStoreAppTagSyncOne 单应用同步：取数结果落库，后续读快照即可。
func TestStoreAppTagSyncOne(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))

	original := storeImageTagFetcher
	t.Cleanup(func() { storeImageTagFetcher = original })
	storeImageTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
			[]StoreRepoTag{{Name: `1.31`}, {Name: `1.30`}}), nil
	}
	if err := storeAppTagSyncOne(app, StoreTypeDocker); err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	snapshot := storeAppTagSnapshotGet(app, StoreTypeDocker)
	if snapshot == nil || snapshot.TagCount != 2 || strings.Compare(snapshot.Warning, ``) != 0 {
		t.Fatalf("同步应落库成功快照: %+v", snapshot)
	}
}
