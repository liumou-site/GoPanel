// store_install_version_test.go 安装记录版本：以用户在安装向导中选择的版本为准，
// 不拿应用描述文件的兜底版本冒充（已安装卡片直接展示这条记录）。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// legacyVersionSpecTOML 镜像 tag 由独立参数决定的描述（不引用版本占位符）
const legacyVersionSpecTOML = `
schema  = "gopanel.store/v1"
ident   = "ddns-go"
name    = "DDNS-Go"
version = "3.5.0"

compose = """
services:
  app:
    image: ${CHANNEL_IMAGE}
"""

[[options]]
name    = "DDNS_GO_TAG"
label   = "镜像标签"
type    = "string"
default = "dev"

[[channels]]
name    = "stable"
default = true
image   = "docker.cnb.cool/owner/ddns-go:${DDNS_GO_TAG}"
`

// TestBuildInstallPlanRecordsSelectedVersion 镜像 tag 由独立参数决定时，
// 安装记录版本仍取用户选定的 tag，而不是描述里的 3.5.0
func TestBuildInstallPlanRecordsSelectedVersion(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v1.0.0`}},
	}, nil)
	app := &storedata.App{
		Ident: `ddns-go`, Name: `DDNS-Go`, RepoKey: `local`, Version: `3.5.0`,
		Repository: `https://cnb.cool/owner/ddns-go`, Spec: legacyVersionSpecTOML,
	}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident: `ddns-go`, Version: `v1.0.0`,
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if strings.Compare(plan.Version, `v1.0.0`) != 0 {
		t.Fatalf("安装记录版本应取所选 tag，实际 %s", plan.Version)
	}
}

// TestStorePendingVersion 「安装中」记录的版本同样按用户选择（tag / 滚动标签）
func TestStorePendingVersion(t *testing.T) {
	app := &storedata.App{Ident: `demo`, Version: `3.5.0`, Spec: devChannelSpecTOML}
	cases := []struct {
		name string
		req  *StoreApplyRequest
		want string
	}{
		{name: "选定版本 tag", req: &StoreApplyRequest{Version: `v1.0.0`}, want: `v1.0.0`},
		{name: "开发版滚动标签", req: &StoreApplyRequest{Channel: StoreChannelDev}, want: `dev`},
		{name: "未选择时回退注册版本", req: &StoreApplyRequest{}, want: `3.5.0`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := storePendingVersion(app, tc.req); strings.Compare(got, tc.want) != 0 {
				t.Fatalf("安装中记录版本不符：got %q want %q", got, tc.want)
			}
		})
	}
	if got := storePendingVersion(nil, &StoreApplyRequest{Version: `v1.0.0`}); strings.Compare(got, ``) != 0 {
		t.Fatalf("应用记录为空时应返回空版本: %q", got)
	}
}
