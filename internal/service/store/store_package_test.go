// store_package_test.go 原生包应用（type = package）的解析、版本与格式测试。
package service

import (
	"runtime"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestNormalizeStorePackage 覆盖 types 必填、仅 rpm/deb、URL 与类型一一对应。
func TestNormalizeStorePackage(t *testing.T) {
	valid := &packageRaw{
		Types:   []string{`rpm`, `deb`, `rpm`},
		Name:    `kiri`,
		Service: `kiri`,
		DebURL:  `https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri_${STORE_APP_VERSION_CORE}_${ARCH}.deb`,
		RPMURL:  `https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri-${STORE_APP_VERSION_CORE}-1.${RPM_ARCH}.rpm`,
	}
	pkg, err := normalizeStorePackage(valid)
	if err != nil {
		t.Fatalf("合法 package 描述被拒绝: %v", err)
	}
	if strings.Compare(strings.Join(pkg.Types, `,`), `rpm,deb`) != 0 {
		t.Errorf("types 应去重保序，实际 %v", pkg.Types)
	}
	cases := []struct {
		name string
		raw  *packageRaw
	}{
		{`缺少 types`, &packageRaw{Name: `kiri`, Service: `kiri`, DebURL: valid.DebURL}},
		{`非法类型`, &packageRaw{Types: []string{`apk`}, Name: `kiri`, Service: `kiri`}},
		{`缺少对应 URL`, &packageRaw{Types: []string{`rpm`, `deb`}, Name: `kiri`, Service: `kiri`, RPMURL: valid.RPMURL}},
		{`多了未声明 URL`, &packageRaw{Types: []string{`deb`}, Name: `kiri`, Service: `kiri`, DebURL: valid.DebURL, RPMURL: valid.RPMURL}},
		{`非法后缀`, &packageRaw{Types: []string{`deb`}, Name: `kiri`, Service: `kiri`, DebURL: strings.Replace(valid.DebURL, `.deb`, `.tar.gz`, 1)}},
		{`非 https`, &packageRaw{Types: []string{`deb`}, Name: `kiri`, Service: `kiri`, DebURL: strings.Replace(valid.DebURL, `https://`, `http://`, 1)}},
		{`非法包名`, &packageRaw{Types: []string{`deb`}, Name: `../kiri`, Service: `kiri`, DebURL: valid.DebURL}},
		{`未知占位符`, &packageRaw{Types: []string{`deb`}, Name: `kiri`, Service: `kiri`, DebURL: strings.Replace(valid.DebURL, `${ARCH}`, `${FOO}`, 1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := normalizeStorePackage(tc.raw); err == nil {
				t.Fatalf("非法描述应被拒绝: %+v", tc.raw)
			}
		})
	}
}

// TestParseStoreAppPackage 验证 type 与 [package] 段双向一致。
func TestParseStoreAppPackage(t *testing.T) {
	specText := `
schema = "gopanel.store/v1"
type = "package"
ident = "kiri"
name = "Kiri"
version = "v0.3.2"
repository = "https://github.com/libracoder/kiri"
open_source = true

[package]
types = ["rpm", "deb"]
name = "kiri"
service = "kiri"
deb_url = "https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri_${STORE_APP_VERSION_CORE}_${ARCH}.deb"
rpm_url = "https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri-${STORE_APP_VERSION_CORE}-1.${RPM_ARCH}.rpm"
`
	spec, err := ParseStoreApp([]byte(specText))
	if err != nil {
		t.Fatalf("解析 package 描述失败: %v", err)
	}
	if !spec.HasType(StoreTypePackage) || spec.Package == nil || len(spec.Package.Types) != 2 {
		t.Fatalf("package 段解析不完整: %+v", spec)
	}
	if _, err := ParseStoreApp([]byte(strings.Replace(specText, `type = "package"`, `type = "binary"`, 1))); err == nil {
		t.Fatal(`[package] 段存在但 type 不含 package 应被拒绝`)
	}
	if _, err := ParseStoreApp([]byte(strings.Replace(specText, "\n[package]\n", "\n", 1))); err == nil {
		t.Fatal(`声明 package 类型但缺少 [package] 段应被拒绝`)
	}
	// 导出后再解析应保持 package 段
	data, err := spec.MarshalTOML()
	if err != nil {
		t.Fatalf("导出描述失败: %v", err)
	}
	if _, err := ParseStoreApp(data); err != nil {
		t.Fatalf("导出描述应可被重新解析: %v\n%s", err, data)
	}
}

// TestStorePackageVersionAndArch 覆盖发布 tag 与资产文件名版本口径分离。
func TestStorePackageVersionAndArch(t *testing.T) {
	deb := `https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri_${STORE_APP_VERSION_CORE}_${ARCH}.deb`
	got := storePackageResolveArch(storePackageResolveVersion(deb, `0.3.0`, `v0.3.2`))
	want := `https://github.com/libracoder/kiri/releases/download/v0.3.2/kiri_0.3.2_` + runtime.GOARCH + `.deb`
	if strings.Compare(got, want) != 0 {
		t.Errorf("DEB 地址 = %s，期望 %s", got, want)
	}
	rpm := `https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri-${STORE_APP_VERSION_CORE}-1.${RPM_ARCH}.rpm`
	got = storePackageResolveArch(storePackageResolveVersion(rpm, `0.3.0`, `v0.3.2`))
	want = `https://github.com/libracoder/kiri/releases/download/v0.3.2/kiri-0.3.2-1.` + storePackageRPMArch() + `.rpm`
	if strings.Compare(got, want) != 0 {
		t.Errorf("RPM 地址 = %s，期望 %s", got, want)
	}
	if strings.Compare(storePackageResolveVersion(`app-${STORE_APP_VERSION_CORE}.deb`, `0.3.0`, ``), `app-0.3.0.deb`) != 0 {
		t.Error(`无 tag 时应使用描述版本核心号`)
	}
}

// TestBuildPackageInstallPlan 验证安装计划按本机包管理器选格式并解析下载地址。
func TestBuildPackageInstallPlan(t *testing.T) {
	specText := `
schema = "gopanel.store/v1"
type = "package"
ident = "kiri"
name = "Kiri"
version = "v0.3.2"

[package]
types = ["rpm", "deb"]
name = "kiri"
service = "kiri"
deb_url = "https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri_${STORE_APP_VERSION_CORE}_${ARCH}.deb"
rpm_url = "https://github.com/libracoder/kiri/releases/download/${STORE_APP_VERSION}/kiri-${STORE_APP_VERSION_CORE}-1.${RPM_ARCH}.rpm"
`
	app := &storedata.App{Ident: `kiri`, Name: `Kiri`, Version: `v0.3.2`, RepoKey: `official`, Spec: specText}
	spec, err := ParseStoreApp([]byte(specText))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	plan, err := (&StoreService{}).buildPackageInstallPlan(app, spec, &StoreApplyRequest{Type: StoreTypePackage})
	if err != nil {
		t.Fatalf("构建原生包安装计划失败: %v", err)
	}
	if plan.Package == nil || strings.Compare(plan.Compose, ``) != 0 {
		t.Fatalf("计划应只有 Package 段且 Compose 为空: %+v", plan)
	}
	format := plan.Package.Format
	if strings.Compare(format, PackageFormatDeb) != 0 && strings.Compare(format, PackageFormatRpm) != 0 {
		t.Fatalf("包格式非法: %s", format)
	}
	if !strings.Contains(plan.Package.URL, `/v0.3.2/`) || strings.Contains(plan.Package.URL, `_v0.3.2`) {
		t.Errorf("版本口径错误: %s", plan.Package.URL)
	}
	if strings.HasSuffix(plan.Package.URL, `.deb`) != (strings.Compare(format, PackageFormatDeb) == 0) {
		t.Errorf("包格式与地址后缀不一致: %s / %s", format, plan.Package.URL)
	}
	if strings.Compare(plan.Package.Service, `kiri`) != 0 || strings.Compare(plan.Package.Name, `kiri`) != 0 {
		t.Errorf("包名 / 服务名错误: %+v", plan.Package)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, ` `), `依赖`) {
		t.Error(`计划应包含无外部依赖提示`)
	}
}

// TestStorePackageCommands 覆盖包管理器与落盘文件名映射。
func TestStorePackageCommands(t *testing.T) {
	if strings.Compare(storePackageManager(PackageFormatDeb), `dpkg`) != 0 || strings.Compare(storePackageManager(PackageFormatRpm), `rpm`) != 0 {
		t.Error(`包管理器映射错误`)
	}
	if strings.Compare(storePackageFile(PackageFormatDeb), `package.deb`) != 0 || strings.Compare(storePackageFile(PackageFormatRpm), `package.rpm`) != 0 {
		t.Error(`安装包落盘名映射错误`)
	}
	if strings.Compare(strings.Join(storePackageInstallArgs(PackageFormatRpm, `package.rpm`), ` `), `rpm -Uvh package.rpm`) != 0 {
		t.Error(`RPM 安装命令错误`)
	}
	if strings.Compare(strings.Join(storePackageUninstallArgs(PackageFormatDeb, `kiri`), ` `), `dpkg -r kiri`) != 0 {
		t.Error(`DEB 卸载命令错误`)
	}
}
