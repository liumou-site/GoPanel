// store_app_latest_version_test.go 应用卡片版本展示口径：平台快照优先，
// 清单 version 仅作兜底；描述变更或从未成功取到平台数据时不得误用旧 tag。
package service

import (
	"errors"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestStoreAppLatestVersionPrefersSnapshot 有可用快照时取平台最新版本形 tag。
func TestStoreAppLatestVersionPrefersSnapshot(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		t.Fatalf("解析描述失败: %v", err)
	}
	result := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `0.1.18`}, {Name: `0.2.2`}, {Name: `latest`}})
	snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, result, nil)
	if snapshot == nil {
		t.Fatal("快照应落库成功")
	}
	if got := storeAppLatestVersion(app, spec, snapshot); strings.Compare(got, `0.2.2`) != 0 {
		t.Fatalf("卡片版本应取平台最新 tag，实际 %q", got)
	}
	if got := storeAppLatestVersionFromMap(app, spec, storeAppTagSnapshotMap()); strings.Compare(got, `0.2.2`) != 0 {
		t.Fatalf("批量快照取最新版本失败，实际 %q", got)
	}
}

// TestStoreAppLatestVersionRejectsStaleSpec 描述变更后旧快照失效，必须回退空值。
func TestStoreAppLatestVersionRejectsStaleSpec(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))
	result := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `0.2.2`}})
	snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, result, nil)
	changed := *app
	changed.Spec = testDockerSpec(`nginx:1.32`)
	changedSpec, err := ParseStoreApp([]byte(changed.Spec))
	if err != nil {
		t.Fatalf("解析变更后的描述失败: %v", err)
	}
	if got := storeAppLatestVersion(&changed, changedSpec, snapshot); strings.Compare(got, ``) != 0 {
		t.Fatalf("描述变更后不应复用旧快照版本，实际 %q", got)
	}
}

// TestStoreAppLatestVersionRejectsFailedSnapshot 只有失败占位、从未成功取数时
// 不能把空快照当平台版本。
func TestStoreAppLatestVersionRejectsFailedSnapshot(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		t.Fatalf("解析描述失败: %v", err)
	}
	snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, nil, errors.New(`镜像仓库接口返回 HTTP 500`))
	if snapshot == nil {
		t.Fatal("失败也应写占位快照")
	}
	if got := storeAppLatestVersion(app, spec, snapshot); strings.Compare(got, ``) != 0 {
		t.Fatalf("失败占位快照不应输出平台版本，实际 %q", got)
	}
}

// TestStoreAppLatestVersionNilSnapshot 无快照（首次同步 / 新应用）时安全返回空。
func TestStoreAppLatestVersionNilSnapshot(t *testing.T) {
	app := &storedata.App{RepoKey: `repo`, Ident: `demo`}
	if got := storeAppLatestVersion(app, nil, nil); strings.Compare(got, ``) != 0 {
		t.Fatalf("空入参应返回空串，实际 %q", got)
	}
}

// TestAppDetailExposesLatestVersion 应用详情与市场卡片同口径透出平台最新版本。
func TestAppDetailExposesLatestVersion(t *testing.T) {
	setupImageTagSyncEnv(t)
	app := newAppTagTestApp(t, `demo`, testDockerSpec(`nginx:1.31`))
	result := newStoreRepoTagsResult(`https://docker.io/library/nginx`, `registry`, storeTagSourceRegistry,
		[]StoreRepoTag{{Name: `0.1.18`}, {Name: `0.2.2`}})
	if snapshot := storeAppTagSnapshotSave(app, StoreTypeDocker, result, nil); snapshot == nil {
		t.Fatal("快照应落库成功")
	}
	view, err := (&StoreService{}).AppDetail(app.Id)
	if err != nil {
		t.Fatalf("查询应用详情失败: %v", err)
	}
	if strings.Compare(view.LatestVersion, `0.2.2`) != 0 {
		t.Fatalf("详情应透出平台最新版本，实际 %q", view.LatestVersion)
	}
}
