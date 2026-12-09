package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeAppUpgradeTarget 解析「目标更新版本」与是否可升级（旧路径单测辅助函数）。
//
// 生产路径已重构为 storeUpgradeInfoFor / storeUpgradeTargetTags（快照同源），
// 此函数仅保留供旧路径单测验证「清单版本领先 / 平台降级 / 短路缓存」等语义。
func storeAppUpgradeTarget(app *storedata.App, spec *StoreAppSpec, currentVersion, typ string) (string, bool) {
	currentVersion = strings.TrimSpace(currentVersion)
	if app == nil || !isStoreVersionTag(currentVersion) {
		return ``, false
	}
	// 落库的最新 tag 已经领先当前版本：直接命中，省掉平台请求
	cached := storeCachedLatestVersion(app)
	if StoreVersionNewer(cached, currentVersion) {
		return cached, true
	}
	// 落库值不占优：向平台要最新 tag，覆盖商店未同步的上游新版本
	latest := cached
	if supported, _ := storeAppTagsSupported(app, typ); supported {
		if spec == nil {
			spec, _ = ParseStoreApp([]byte(app.Spec))
		}
		if result, err := storeVersionTagFetcher(app, spec, typ); err == nil && result != nil {
			if tag := firstStoreVersionTagName(result.Tags); strings.Compare(tag, ``) != 0 {
				latest = tag
			}
		}
	}
	if !StoreVersionNewer(latest, currentVersion) {
		return ``, false
	}
	return latest, true
}

// storeCachedLatestVersion 清单登记的最新版本（旧路径单测辅助函数）。
// 只认版本形值，避免 dev / latest 这类滚动标签参与版本比较。
func storeCachedLatestVersion(app *storedata.App) string {
	if app == nil {
		return ``
	}
	version := strings.TrimSpace(app.Version)
	if !isStoreVersionTag(version) {
		return ``
	}
	return version
}

// stubUpgradableFetcher 替换平台取数入口并统计调用次数（验证短路/降级路径）
func stubUpgradableFetcher(t *testing.T, result *StoreRepoTagsResult, err error) *int {
	t.Helper()
	original := storeVersionTagFetcher
	calls := 0
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		calls++
		return result, err
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })
	return &calls
}

// sshfsGoApp 复现用户场景：清单 version 停留在 0.4.0，
// 项目地址指向 cnb.cool/liuyi178/sshfs-go（上游实际已发布 v0.4.1）。
func sshfsGoApp() *storedata.App {
	return &storedata.App{
		RepoKey:    `official`,
		Ident:      `sshfs-go`,
		Version:    `0.4.0`,
		Repository: `https://cnb.cool/liuyi178/sshfs-go`,
		Type:       `binary`,
	}
}

// TestUpgradableDetectsUnsyncedRelease 商店尚未同步、清单仍是 0.4.0 时，
// 平台最新 tag v0.4.1 仍应让已安装的 v0.4.0 显示可升级。
func TestUpgradableDetectsUnsyncedRelease(t *testing.T) {
	calls := stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.4.1`}, {Name: `v0.4.0`}, {Name: `v0.3.0`}},
	}, nil)

	if _, up := storeAppUpgradeTarget(sshfsGoApp(), nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("平台已发布 v0.4.1，已安装 v0.4.0 应判定为可升级")
	}
	if *calls != 1 {
		t.Fatalf("落库 tag 与安装版本相等时应请求平台一次，实际 %d 次", *calls)
	}
}

// TestUpgradableUsesCachedVersionWithoutFetch 清单版本已领先时零网络开销
func TestUpgradableUsesCachedVersionWithoutFetch(t *testing.T) {
	calls := stubUpgradableFetcher(t, nil, errTestVersionTags{})
	app := sshfsGoApp()
	app.Version = `0.4.1`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("清单版本 0.4.1 应直接判定可升级")
	}
	if *calls != 0 {
		t.Fatalf("清单版本已领先时不应请求平台，实际 %d 次", *calls)
	}
}

// TestUpgradableFallsBackWhenPlatformDown 平台不可读时降级到清单版本
func TestUpgradableFallsBackWhenPlatformDown(t *testing.T) {
	stubUpgradableFetcher(t, nil, errTestVersionTags{})
	app := sshfsGoApp()
	app.Version = `0.4.1`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); !up {
		t.Fatal("平台不可读时应按清单版本判定")
	}
	app.Version = `0.4.0`
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); up {
		t.Fatal("清单版本与安装版本相等时不应提示可升级")
	}
}

// TestUpgradableNoFalsePositive 相等 / 更旧 / 滚动标签 / 无版本 tag 均不提示升级
func TestUpgradableNoFalsePositive(t *testing.T) {
	stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v0.4.1`}},
	}, nil)

	cases := []struct {
		name      string
		installed string
		app       *storedata.App
	}{
		{name: `版本相等`, installed: `v0.4.1`, app: sshfsGoApp()},
		{name: `安装版本更新`, installed: `v0.5.0`, app: sshfsGoApp()},
		{name: `滚动标签开发版`, installed: `dev`, app: sshfsGoApp()},
		{name: `安装版本为空`, installed: ``, app: sshfsGoApp()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, up := storeAppUpgradeTarget(tc.app, nil, tc.installed, StoreTypeBinary); up {
				t.Fatalf("安装版本 %q 不应提示可升级", tc.installed)
			}
		})
	}

	// 平台只有滚动标签时，firstStoreVersionTagName 返回空，不能误报
	app := sshfsGoApp()
	app.Version = `0.4.0`
	calls := stubUpgradableFetcher(t, &StoreRepoTagsResult{
		Platform: `cnb`, Tags: []StoreRepoTag{{Name: `latest`}, {Name: `dev`}},
	}, nil)
	if _, up := storeAppUpgradeTarget(app, nil, `v0.4.0`, StoreTypeBinary); up {
		t.Fatal("平台只有滚动标签时不应提示可升级")
	}
	if *calls != 1 {
		t.Fatalf("落库 tag 为空时应请求平台一次，实际 %d 次", *calls)
	}
}

// TestAppRepoTagsForTypeUsesGitTagForBinary 双形态应用（如 share-go）切到 binary
// 部署时，版本列表必须取源码 Git tag（带 v 前缀），不能沿用 Docker 镜像 tag
// （无 v）——否则二进制安装链接按无 v 拼接，Release 归档会 404。
func TestAppRepoTagsForTypeUsesGitTagForBinary(t *testing.T) {
	repo := setupImageTagSyncEnv(t)
	app := &storedata.App{
		RepoKey: `official`, Ident: `share-go`, Name: `share-go`, Version: `0.1.7`,
		Type: `docker`, Repository: `https://cnb.cool/liuyi178/share-go`,
		Spec: `schema = "gopanel.store/v1"
type = ["docker", "binary"]
ident = "share-go"
name = "share-go"
version = "0.1.7"
repository = "https://cnb.cool/liuyi178/share-go"
compose = """
services:
  server:
    image: docker.cnb.cool/liuyi178/share-go/server:${STORE_IMAGE_TAG}
"""
[[channels]]
name = "stable"
image = "docker.cnb.cool/liuyi178/share-go/server:${STORE_IMAGE_TAG}"
default = true
[binary]
url = "https://cnb.cool/liuyi178/share-go/-/releases/download/0.1.7/share-go-server-linux-${ARCH}.tar.gz"
binary_path = "share-go-server"
unit = """
[Service]
ExecStart=${BINARY}
"""
`,
	}
	if err := repo.Upsert(app); err != nil {
		t.Fatalf("写入应用失败: %v", err)
	}

	// 桩掉两个取数入口：docker 返回无 v 的镜像 tag，binary 返回带 v 的 Git tag
	origImage, origGit := storeImageTagFetcher, storeGitTagFetcher
	t.Cleanup(func() { storeImageTagFetcher, storeGitTagFetcher = origImage, origGit })
	storeImageTagFetcher = func(*StoreAppSpec, string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Source: storeTagSourceRegistry,
			Tags: []StoreRepoTag{{Name: `0.1.18`}}}, nil
	}
	storeGitTagFetcher = func(string) (*StoreRepoTagsResult, error) {
		return &StoreRepoTagsResult{Source: storeTagSourceGit,
			Tags: []StoreRepoTag{{Name: `v0.1.18`}}}, nil
	}
	s := &StoreService{}

	// 默认（docker）：版本取镜像 tag（无 v）
	dockerResult, err := s.AppRepoTagsForType(app.Id, true, StoreTypeDocker)
	if err != nil {
		t.Fatalf("docker 版本列表失败: %v", err)
	}
	if strings.Compare(dockerResult.Source, storeTagSourceRegistry) != 0 || strings.Compare(dockerResult.Tags[0].Name, `0.1.18`) != 0 {
		t.Fatalf("docker 版本应取镜像 tag（无 v）, got %+v", dockerResult)
	}

	// 切到 binary：版本取源码 Git tag（带 v）
	binaryResult, err := s.AppRepoTagsForType(app.Id, true, StoreTypeBinary)
	if err != nil {
		t.Fatalf("binary 版本列表失败: %v", err)
	}
	if strings.Compare(binaryResult.Source, storeTagSourceGit) != 0 || strings.Compare(binaryResult.Tags[0].Name, `v0.1.18`) != 0 {
		t.Fatalf("binary 版本应取源码 Git tag（带 v）, got %+v", binaryResult)
	}

	// 非法类型应拒绝
	if _, err := s.AppRepoTagsForType(app.Id, false, `invalid`); err == nil {
		t.Fatal("不支持的部署类型应报错")
	}
}
