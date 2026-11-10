// store_version_tag_test.go 安装版本解析：平台 tag 优先、失败回退注册版本、
// 显式版本的命中校验，以及「镜像是否真的随版本变化」的判定。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// stubVersionTags 替换平台取数入口（避免单测访问真实平台），返回固定结果
func stubVersionTags(t *testing.T, result *StoreRepoTagsResult, err error) {
	t.Helper()
	original := storeVersionTagFetcher
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec) (*StoreRepoTagsResult, error) {
		return result, err
	}
	t.Cleanup(func() { storeVersionTagFetcher = original })
}

// versionTagApp 构造一条带项目地址的应用记录
func versionTagApp() *storedata.App {
	return &storedata.App{
		RepoKey:    `official`,
		Ident:      `demo`,
		Version:    `1.0.0`,
		Repository: `https://cnb.cool/owner/demo`,
		LastAppURL: `https://cnb.cool/owner/store/-/git/raw/main/demo.toml`,
		File:       `demo.toml`,
	}
}

// versionTagSpec 构造消费版本占位符的应用描述
func versionTagSpec() *StoreAppSpec {
	return &StoreAppSpec{
		Ident:    `demo`,
		Name:     `Demo`,
		Version:  `1.0.0`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.cnb.cool/owner/demo:${STORE_APP_VERSION}`, Default: true}},
	}
}

func TestResolveStoreAppVersionDefaultsToLatestTag(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`,
		Source:   storeTagSourceGit,
		Tags:     []StoreRepoTag{{Name: `v1.9.1`}, {Name: `v1.9.0`}},
	}, nil)
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{})
	if err != nil {
		t.Fatalf("解析默认版本不应报错: %v", err)
	}
	if tag != `v1.9.1` {
		t.Fatalf("默认版本应取平台最新 tag，实际 %q", tag)
	}
	if len(warnings) != 0 {
		t.Fatalf("平台可用时不应产生回退告警: %v", warnings)
	}
}

func TestResolveStoreAppVersionFallsBackToRegisteredVersion(t *testing.T) {
	stubVersionTags(t, nil, errTestVersionTags{})
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{})
	if err != nil {
		t.Fatalf("平台不可用不应阻断安装: %v", err)
	}
	if tag != `` {
		t.Fatalf("回退时不应覆盖安装版本，实际 %q", tag)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `1.0.0`) {
		t.Fatalf("回退应提示按注册版本安装，实际 %v", warnings)
	}
}

func TestResolveStoreAppVersionEmptyTagList(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{}}, nil)
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{})
	if err != nil || tag != `` {
		t.Fatalf("无 tag 时应回退注册版本: tag=%q err=%v", tag, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `暂无`) {
		t.Fatalf("无 tag 时应提示平台暂无可用的版本 tag，实际 %v", warnings)
	}
}

func TestResolveStoreAppVersionExplicitTag(t *testing.T) {
	result := &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v1.9.1`}, {Name: `v1.9.0`}}}
	stubVersionTags(t, result, nil)
	tag, _, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v1.9.0`})
	if err != nil || tag != `v1.9.0` {
		t.Fatalf("显式选定的 tag 应原样返回: tag=%q err=%v", tag, err)
	}
	// 不在列表内的 tag：拒绝（防止任意字符串注入镜像地址）
	if _, _, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v9.9.9`}); err == nil {
		t.Fatal("不在平台列表内的 tag 应校验失败")
	}
	// 平台不可用且显式指定了版本：无法校验，拒绝
	stubVersionTags(t, nil, errTestVersionTags{})
	if _, _, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v1.9.0`}); err == nil {
		t.Fatal("平台不可用时显式版本应校验失败")
	}
}

func TestResolveStoreAppVersionWithoutVersionPlaceholder(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil)
	spec := &StoreAppSpec{
		Ident:    `demo`,
		Version:  `1.0.0`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.cnb.cool/owner/demo:latest`, Default: true}},
	}
	// 镜像写死 tag：默认版本不覆盖（否则安装记录与实际镜像脱节）
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), spec, &StoreApplyRequest{})
	if err != nil || tag != `` || len(warnings) != 0 {
		t.Fatalf("镜像不随版本变化时不应覆盖安装版本: tag=%q warnings=%v err=%v", tag, warnings, err)
	}
	// 显式选定版本：仍然允许（用户可能只想对齐记录），但要提示镜像不受影响
	tag, warnings, err = resolveStoreAppVersion(versionTagApp(), spec, &StoreApplyRequest{Version: `v1.9.1`})
	if err != nil || tag != `v1.9.1` {
		t.Fatalf("显式版本应被接受: tag=%q err=%v", tag, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `未引用版本占位符`) {
		t.Fatalf("镜像不随版本变化时应给出提示，实际 %v", warnings)
	}
}

func TestStoreAppConsumesVersion(t *testing.T) {
	cases := []struct {
		name string
		spec *StoreAppSpec
		want bool
	}{
		{name: "渠道镜像引用内置版本", spec: versionTagSpec(), want: true},
		{name: "编排引用内置版本", spec: &StoreAppSpec{
			Compose: "services:\n  a:\n    image: demo:${STORE_APP_VERSION}\n",
		}, want: true},
		{name: "编排引用 VERSION 占位", spec: &StoreAppSpec{
			Compose: "services:\n  a:\n    image: demo:${VERSION}\n",
		}, want: true},
		{name: "二进制下载地址硬编码描述版本", spec: &StoreAppSpec{
			Version: `1.2.3`,
			Binary:  &StoreBinary{URL: `https://example.com/download/v1.2.3/app.tar.gz`},
		}, want: true},
		{name: "镜像写死 latest", spec: &StoreAppSpec{
			Channels: []StoreChannel{{Image: `demo:latest`}},
		}, want: false},
		{name: "空描述", spec: nil, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := storeAppConsumesVersion(tc.spec); got != tc.want {
				t.Fatalf("storeAppConsumesVersion() = %v, 期望 %v", got, tc.want)
			}
		})
	}
}

func TestStoreAppRepoURL(t *testing.T) {
	cases := []struct {
		name string
		app  *storedata.App
		want string
	}{
		{
			name: "repository 优先",
			app:  &storedata.App{Repository: `https://github.com/owner/repo`, Homepage: `https://example.com`},
			want: `https://github.com/owner/repo`,
		},
		{
			name: "未声明 repository 时取自注册文件所在仓库",
			app:  &storedata.App{LastAppURL: `https://cnb.cool/owner/repo/-/git/raw/main/GoPanel.toml`},
			want: `https://cnb.cool/owner/repo`,
		},
		{
			name: "最后回退 homepage",
			app:  &storedata.App{Homepage: `https://gitee.com/owner/repo`},
			want: `https://gitee.com/owner/repo`,
		},
		{
			name: "都无法识别平台",
			app:  &storedata.App{LastAppURL: `https://example.com/app.toml`, Homepage: `https://example.com`},
			want: ``,
		},
		{name: "空记录", app: nil, want: ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := storeAppRepoURL(tc.app); got != tc.want {
				t.Fatalf("storeAppRepoURL() = %q, 期望 %q", got, tc.want)
			}
		})
	}
}

func TestStoreAppTagsSupported(t *testing.T) {
	supported, platform := storeAppTagsSupported(versionTagApp())
	if !supported || platform != `cnb` {
		t.Fatalf("声明 CNB 项目地址的应用应可拉取版本列表: supported=%v platform=%q", supported, platform)
	}
	offline := &storedata.App{RepoKey: StoreOfflineRepoKey, Ident: `demo`, Repository: `https://cnb.cool/owner/demo`}
	if supported, _ := storeAppTagsSupported(offline); supported {
		t.Fatal("离线导入的应用不应拉取平台版本列表")
	}
	if supported, platform := storeAppTagsSupported(&storedata.App{Ident: `demo`}); supported || platform != `` {
		t.Fatalf("无项目地址的应用不应可拉取: supported=%v platform=%q", supported, platform)
	}
}

// errTestVersionTags 平台取数失败的桩错误
type errTestVersionTags struct{}

func (errTestVersionTags) Error() string { return `平台连接失败` }
