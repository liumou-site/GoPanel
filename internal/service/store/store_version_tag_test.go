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
	storeVersionTagFetcher = func(*storedata.App, *StoreAppSpec, string) (*StoreRepoTagsResult, error) {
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
	if strings.Compare(tag, `v1.9.1`) != 0 {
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
	if strings.Compare(tag, ``) != 0 {
		t.Fatalf("回退时不应覆盖安装版本，实际 %q", tag)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `1.0.0`) {
		t.Fatalf("回退应提示按注册版本安装，实际 %v", warnings)
	}
}

func TestResolveStoreAppVersionEmptyTagList(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{}}, nil)
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{})
	if err != nil || strings.Compare(tag, ``) != 0 {
		t.Fatalf("无 tag 时应回退注册版本: tag=%q err=%v", tag, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `暂无`) {
		t.Fatalf("无 tag 时应提示平台暂无可用的版本 tag，实际 %v", warnings)
	}
}

func TestResolveStoreAppVersionExplicitTag(t *testing.T) {
	result := &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v1.9.1`}, {Name: `v1.9.0`}}}
	stubVersionTags(t, result, nil)
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v1.9.0`})
	if err != nil || strings.Compare(tag, `v1.9.0`) != 0 || len(warnings) != 0 {
		t.Fatalf("命中平台列表的 tag 应原样返回: tag=%q warnings=%v err=%v", tag, warnings, err)
	}
	// 不在列表内但格式合法的 tag：保留自定义 tag，仅提示
	tag, warnings, err = resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v9.9.9`})
	if err != nil || strings.Compare(tag, `v9.9.9`) != 0 {
		t.Fatalf("自定义 tag 应允许安装: tag=%q err=%v", tag, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `不在平台当前版本列表`) {
		t.Fatalf("自定义 tag 应提示未命中列表: %v", warnings)
	}
	// 平台不可用且显式指定了版本：仍按自定义 tag 安装，不再拒绝
	stubVersionTags(t, nil, errTestVersionTags{})
	tag, warnings, err = resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `v1.9.0`})
	if err != nil || strings.Compare(tag, `v1.9.0`) != 0 {
		t.Fatalf("平台不可用时应保留自定义 tag: tag=%q err=%v", tag, err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `自定义 tag`) {
		t.Fatalf("平台不可用时应给出自定义 tag 告警: %v", warnings)
	}
	// 非法 tag 仍拒绝（防止空格 / 路径字符注入镜像地址）
	if _, _, err = resolveStoreAppVersion(versionTagApp(), versionTagSpec(), &StoreApplyRequest{Version: `bad tag/with:slash`}); err == nil {
		t.Fatal("非法 tag 应校验失败")
	}
}

// TestResolveStoreAppVersionIgnoresImageTemplate 版本口径不再判断镜像是否
// 引用版本占位符：未选 tag 时一律取平台最新 tag，应用描述负责让镜像跟随。
func TestResolveStoreAppVersionIgnoresImageTemplate(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{Platform: `cnb`, Tags: []StoreRepoTag{{Name: `v1.9.1`}}}, nil)
	spec := &StoreAppSpec{
		Ident:    `demo`,
		Version:  `1.0.0`,
		Channels: []StoreChannel{{Name: StoreChannelStable, Image: `docker.cnb.cool/owner/demo:latest`, Default: true}},
	}
	tag, warnings, err := resolveStoreAppVersion(versionTagApp(), spec, &StoreApplyRequest{})
	if err != nil || strings.Compare(tag, `v1.9.1`) != 0 || len(warnings) != 0 {
		t.Fatalf("未选 tag 时应取平台最新 tag: tag=%q warnings=%v err=%v", tag, warnings, err)
	}
	tag, warnings, err = resolveStoreAppVersion(versionTagApp(), spec, &StoreApplyRequest{Version: `v1.9.1`})
	if err != nil || strings.Compare(tag, `v1.9.1`) != 0 || len(warnings) != 0 {
		t.Fatalf("显式 tag 应原样采用: tag=%q warnings=%v err=%v", tag, warnings, err)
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
			if got := storeAppRepoURL(tc.app); strings.Compare(got, tc.want) != 0 {
				t.Fatalf("storeAppRepoURL() = %q, 期望 %q", got, tc.want)
			}
		})
	}
}

func TestStoreAppTagsSupported(t *testing.T) {
	// Docker 应用（CNB 制品库镜像）：镜像标签即可拉取，项目地址可有可无
	supported, platform := storeAppTagsSupported(&storedata.App{
		Ident: `demo`, Spec: dockerCNBTagSpecTOML,
	})
	if !supported || strings.Compare(platform, `cnb`) != 0 {
		t.Fatalf("CNB 制品库镜像的 Docker 应用应可拉取版本列表: supported=%v platform=%q", supported, platform)
	}
	// Docker 应用（Docker Hub 镜像）：标准镜像仓库 v2 拉取
	supported, platform = storeAppTagsSupported(&storedata.App{
		Ident: `nginx`, Spec: `
schema  = "gopanel.store/v1"
ident   = "nginx"
[[channels]]
name  = "stable"
image = "docker.io/library/nginx:1.27"
`})
	if !supported || strings.Compare(platform, `registry`) != 0 {
		t.Fatalf("Docker Hub 镜像的 Docker 应用应可拉取版本列表: supported=%v platform=%q", supported, platform)
	}
	// 二进制应用：按项目地址判定
	supported, platform = storeAppTagsSupported(&storedata.App{
		Ident: `demo`, Type: StoreTypeBinary, Repository: `https://cnb.cool/owner/demo`,
	})
	if !supported || strings.Compare(platform, `cnb`) != 0 {
		t.Fatalf("声明 CNB 项目地址的二进制应用应可拉取版本列表: supported=%v platform=%q", supported, platform)
	}
	offline := &storedata.App{RepoKey: StoreOfflineRepoKey, Ident: `demo`, Repository: `https://cnb.cool/owner/demo`}
	if supported, _ := storeAppTagsSupported(offline); supported {
		t.Fatal("离线导入的应用不应拉取平台版本列表")
	}
	// Docker 应用未声明任何可识别镜像时无从拉取
	if supported, platform := storeAppTagsSupported(&storedata.App{Ident: `demo`}); supported || strings.Compare(platform, ``) != 0 {
		t.Fatalf("无可识别镜像引用的 Docker 应用不应可拉取: supported=%v platform=%q", supported, platform)
	}
}

// dockerCNBTagSpecTOML CNB 制品库镜像的 Docker 应用描述（安装版本 == 镜像标签）
const dockerCNBTagSpecTOML = `
schema  = "gopanel.store/v1"
ident   = "demo"
[[channels]]
name  = "stable"
image = "docker.cnb.cool/owner/demo:latest"
`

// errTestVersionTags 平台取数失败的桩错误
type errTestVersionTags struct{}

func (errTestVersionTags) Error() string { return `平台连接失败` }
