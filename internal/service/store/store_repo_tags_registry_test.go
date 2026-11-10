// store_repo_tags_registry_test.go 制品库 tag 回落：镜像引用解析、
// 「仓库 slug + 制品名」拆分，以及无令牌时不发请求的降级口径。
package service

import (
	"strings"
	"testing"
)

func TestStoreImageRepo(t *testing.T) {
	cases := []struct {
		name string
		ref  string
		host string
		path string
		ok   bool
	}{
		{name: "CNB 制品库同名镜像", ref: `docker.cnb.cool/owner/app:v1.0.0`, host: `docker.cnb.cool`, path: `owner/app`, ok: true},
		{name: "无 tag", ref: `docker.cnb.cool/owner/app`, host: `docker.cnb.cool`, path: `owner/app`, ok: true},
		{name: "带 digest", ref: `docker.cnb.cool/owner/app@sha256:abcd`, host: `docker.cnb.cool`, path: `owner/app`, ok: true},
		{name: "registry 端口不算 tag", ref: `reg.example.com:5000/owner/app:1.2.3`, host: `reg.example.com:5000`, path: `owner/app`, ok: true},
		{name: "Docker Hub 单段", ref: `mysql:8.4`, ok: false},
		{name: "Docker Hub 两级", ref: `library/mysql:8.4`, ok: false},
		{name: "未渲染的占位符", ref: `${DBX_IMAGE}:1.0`, ok: false},
		{name: "空引用", ref: `  `, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, path, ok := storeImageRepo(tc.ref)
			if ok != tc.ok || host != tc.host || path != tc.path {
				t.Fatalf("storeImageRepo(%q) = (%q, %q, %v)，期望 (%q, %q, %v)",
					tc.ref, host, path, ok, tc.host, tc.path, tc.ok)
			}
		})
	}
}

func TestIsStoreCNBRegistryHost(t *testing.T) {
	for _, host := range []string{`docker.cnb.cool`, `DOCKER.CNB.COOL`, `mirror.docker.cnb.cool`} {
		if !isStoreCNBRegistryHost(host) {
			t.Fatalf("%s 应识别为 CNB 制品库", host)
		}
	}
	for _, host := range []string{`ccr.ccs.tencentyun.com`, `docker.io`, `cnb.cool`, ``} {
		if isStoreCNBRegistryHost(host) {
			t.Fatalf("%s 不应识别为 CNB 制品库", host)
		}
	}
}

func TestStoreRegistryPackageOf(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		slug    string
		wantPkg storeRegistryPackage
	}{
		{
			name: "同名制品取仓库名",
			path: `owner/app`, slug: `owner/app`,
			wantPkg: storeRegistryPackage{Slug: `owner/app`, Name: `app`},
		},
		{
			name: "非同名制品取剩余段",
			path: `owner/app/web`, slug: `owner/app`,
			wantPkg: storeRegistryPackage{Slug: `owner/app`, Name: `web`},
		},
		{
			name: "多级 namespace",
			path: `org/sub/app`, slug: `org/sub/app`,
			wantPkg: storeRegistryPackage{Slug: `org/sub/app`, Name: `app`},
		},
		{
			name: "无法与仓库对齐时末段为制品名",
			path: `other/app`, slug: `owner/app`,
			wantPkg: storeRegistryPackage{Slug: `other`, Name: `app`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkg, ok := storeRegistryPackageOf(tc.path, tc.slug)
			if !ok || pkg != tc.wantPkg {
				t.Fatalf("storeRegistryPackageOf(%q, %q) = %+v (ok=%v)，期望 %+v",
					tc.path, tc.slug, pkg, ok, tc.wantPkg)
			}
		})
	}
	if _, ok := storeRegistryPackageOf(`single`, `owner/app`); ok {
		t.Fatal("单段路径无法拆分仓库与制品名")
	}
}

func TestStoreSpecRegistryImages(t *testing.T) {
	spec := &StoreAppSpec{
		Version:  `1.0.0`,
		Channels: []StoreChannel{{Image: `docker.cnb.cool/owner/app:${STORE_APP_VERSION}`}},
		Compose:  "services:\n  app:\n    image: \"${CHANNEL_IMAGE}\"\n  db:\n    image: postgres:18\n",
	}
	images := storeSpecRegistryImages(spec)
	if len(images) != 2 {
		t.Fatalf("应收集渠道镜像与编排 image 行，实际 %v", images)
	}
	if images[0] != `docker.cnb.cool/owner/app:1.0.0` {
		t.Fatalf("渠道镜像应按描述版本渲染: %s", images[0])
	}
	if images[1] != `postgres:18` {
		t.Fatalf("编排 image 行应去掉引号: %s", images[1])
	}
}

// TestStoreAppRegistryTagsWithoutToken 未配置访问令牌时不发请求，直接返回错误由上层降级
func TestStoreAppRegistryTagsWithoutToken(t *testing.T) {
	t.Setenv(storeCNBTokenEnv, ``)
	t.Setenv(storeCNBTokenFallbackEnv, ``)
	spec := &StoreAppSpec{Channels: []StoreChannel{{Image: `docker.cnb.cool/owner/app:latest`}}}
	_, err := storeAppRegistryTags(spec, `owner/app`)
	if err == nil {
		t.Fatal("无令牌时制品库回落应返回错误（由调用方回退注册版本）")
	}
	if !strings.Contains(err.Error(), `tag`) {
		t.Fatalf("错误信息应说明无可读 tag: %v", err)
	}
}

// TestStoreAppVersionTagsWithoutRepoURL 无项目地址时不做 Git 拉取，直接报错降级
func TestStoreAppVersionTagsWithoutRepoURL(t *testing.T) {
	t.Setenv(storeCNBTokenEnv, ``)
	t.Setenv(storeCNBTokenFallbackEnv, ``)
	if _, err := storeAppVersionTags(nil, &StoreAppSpec{}); err == nil {
		t.Fatal("无应用记录时应返回错误")
	}
}
