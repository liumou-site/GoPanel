// store_binary_test.go 二进制应用类型（type = binary）的规格解析与校验测试。
// 注意：本文件属于 store 包，Windows 上整包编译受 internal/service/firewall
// 的 Linux-only 文件（forward_socat.go）影响，请在 Linux GOOS 下以
// `go vet` 或交叉编译验证（等价于测试文件编译通过）。
package service

import (
	"runtime"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// TestStoreBinarySpecParse 二进制应用规格解析：type=binary + [binary] 段
func TestStoreBinarySpecParse(t *testing.T) {
	toml := `
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
type = "binary"
compose = ""

[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "bin/demo"
symlink = true
unit = """
[Unit]
Description=Demo

[Service]
ExecStart=${BINARY} --config ${WORKDIR}/config.toml
Restart=on-failure
"""
`
	spec, err := ParseStoreApp([]byte(toml))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if spec.Type != StoreTypeBinary {
		t.Fatalf("Type 应为 binary，得到 %q", spec.Type)
	}
	if spec.Binary == nil {
		t.Fatal("Binary 段应为非空")
	}
	if spec.Binary.URL != `https://example.com/demo.tar.gz` {
		t.Errorf("URL 解析错误: %q", spec.Binary.URL)
	}
	if spec.Binary.BinaryPath != `bin/demo` {
		t.Errorf("BinaryPath 解析错误: %q", spec.Binary.BinaryPath)
	}
	if !spec.Binary.Symlink {
		t.Error("Symlink 应为 true")
	}
	if !strings.Contains(spec.Binary.Unit, `[Service]`) {
		t.Error("Unit 应包含 [Service] 段")
	}
}

// TestStoreBinarySpecDefaultType 未声明 type 的应用归为 docker（既有应用不受影响）
func TestStoreBinarySpecDefaultType(t *testing.T) {
	toml := `
ident = "legacy"
name = "Legacy"
compose = "services: {}"
`
	spec, err := ParseStoreApp([]byte(toml))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if spec.Type != StoreTypeDocker {
		t.Fatalf("缺省 Type 应为 docker，得到 %q", spec.Type)
	}
	if spec.Binary != nil {
		t.Error("未声明 binary 段时 Binary 应为 nil")
	}
}

// TestStoreBinarySpecReject 非法声明的拒绝路径（缺 url / 非 .tar.gz /
// 路径越界 / 缺 unit / 类型互斥 / 未声明 binary 段）
func TestStoreBinarySpecReject(t *testing.T) {
	cases := []struct {
		name string
		toml string
		want string
	}{
		{
			name: `缺 url`,
			toml: `type = "binary"
[binary]
binary_path = "demo"
unit = "[Service]"
`,
			want: `下载地址`,
		},
		{
			name: `非 .tar.gz 归档`,
			toml: `type = "binary"
[binary]
url = "https://example.com/demo.zip"
binary_path = "demo"
unit = "[Service]"
`,
			want: `.tar.gz`,
		},
		{
			name: `二进制路径越界`,
			toml: `type = "binary"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "../evil/demo"
unit = "[Service]"
`,
			want: `安全相对路径`,
		},
		{
			name: `缺 unit`,
			toml: `type = "binary"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
`,
			want: `systemd 单元配置`,
		},
		{
			name: `unit 缺 [Service] 段`,
			toml: `type = "binary"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
unit = "[Unit]"
`,
			want: `[Service]`,
		},
		{
			name: `声明 [binary] 但 type 非 binary`,
			toml: `type = "docker"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "demo"
unit = "[Service]"
`,
			want: `type 不含 binary`,
		},
		{
			name: `type = binary 但缺 [binary] 段`,
			toml: `type = "binary"
compose = "services: {}"
`,
			want: `缺少 [binary]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseStoreApp([]byte(tc.toml))
			if err == nil {
				t.Fatalf("应解析失败（期望包含 %q）", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误信息 %q 未包含期望片段 %q", err.Error(), tc.want)
			}
		})
	}
}

// TestSafeStoreUnitName 单元名清洗：非法字符折叠、保留 .service 后缀
func TestSafeStoreUnitName(t *testing.T) {
	cases := []struct{ in, want string }{
		{`demo`, `gopanel-demo.service`},
		{`my-app_2`, `gopanel-my-app_2.service`},
		{`a/b..c`, `gopanel-a-b-c.service`},
		{`../../etc/passwd`, `gopanel-etc-passwd.service`},
		{``, `gopanel-app.service`},
		{`  `, `gopanel-app.service`},
	}
	for _, tc := range cases {
		if got := safeStoreUnitName(tc.in); got != tc.want {
			t.Errorf("safeStoreUnitName(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestStoreBinaryRenderUnit ${WORKDIR} / ${BINARY} / 安装变量占位符替换 + EnvironmentFile 注入
func TestStoreBinaryRenderUnit(t *testing.T) {
	got := storeBinaryRenderUnit(
		`ExecStart=${BINARY} --dir ${WORKDIR}`,
		`/data/store/x/demo`,
		`/data/store/x/demo/bin/demo`,
		nil,
	)
	if !strings.Contains(got, `/data/store/x/demo/bin/demo --dir /data/store/x/demo`) {
		t.Errorf("占位符未正确替换: %q", got)
	}
	// 安装变量占位符必须替换成字面值：systemd 不会用 EnvironmentFile 的变量
	// 展开 ExecStart，留下 ${LOG_LEVEL} 会变成空参数，导致应用启动失败。
	rendered := storeBinaryRenderUnit(
		`[Service]
EnvironmentFile=${WORKDIR}/.env
ExecStart=${BINARY} serve -addr ${WEB_HOST}:${WEB_PORT} -log-level ${LOG_LEVEL}`,
		`/data/store/x/demo`,
		`/data/store/x/demo/bin/demo`,
		map[string]string{`WEB_HOST`: `0.0.0.0`, `WEB_PORT`: `9871`, `LOG_LEVEL`: `info`},
	)
	if !strings.Contains(rendered, `ExecStart=/data/store/x/demo/bin/demo serve -addr 0.0.0.0:9871 -log-level info`) {
		t.Errorf("安装变量占位符未替换: %q", rendered)
	}
	// 无 [Service] 段的模板不做注入（实际使用由规范强制含 [Service]，此处仅为兼容占位测试）
	if strings.Contains(got, `EnvironmentFile=`) {
		t.Errorf("无 [Service] 段不应注入 EnvironmentFile: %q", got)
	}
	// 含 [Service] 段时自动注入 EnvironmentFile=-<workdir>/.env（- 前缀缺失不阻断启动）
	got = storeBinaryRenderUnit(
		`[Unit]
Description=demo

[Service]
ExecStart=${BINARY} --dir ${WORKDIR}
`,
		`/data/store/x/demo`,
		`/data/store/x/demo/bin/demo`,
		nil,
	)
	if !strings.Contains(got, `EnvironmentFile=-/data/store/x/demo/.env`) {
		t.Errorf("应在 [Service] 段注入 EnvironmentFile: %q", got)
	}
	// 作者已显式声明 EnvironmentFile 时不重复注入
	got = storeBinaryRenderUnit(
		`[Service]
EnvironmentFile=/etc/demo.conf
ExecStart=${BINARY}
`,
		`/data/store/x/demo`,
		`/data/store/x/demo/bin/demo`,
		nil,
	)
	if strings.Count(got, `EnvironmentFile=`) != 1 {
		t.Errorf("显式声明 EnvironmentFile 不应重复注入: %q", got)
	}
}

// TestStoreBinaryArchPlaceholder ${ARCH} 架构占位符：url / binary_path 按
// 主机架构解析（归档地址与包内文件名都带架构后缀的多架构发布形态）。
// 描述原文保持模板不变，解析只发生在安装计划与预览里。
func TestStoreBinaryArchPlaceholder(t *testing.T) {
	toml := `
schema = "gopanel.store/v1"
ident = "multiarch"
name = "MultiArch"
type = "binary"
arch = ["amd64", "arm64"]

[binary]
url = "https://example.com/demo-linux-${ARCH}.tar.gz"
binary_path = "demo-linux-${ARCH}"
unit = """
[Unit]
Description=Demo

[Service]
ExecStart=${BINARY}
"""
`
	spec, err := ParseStoreApp([]byte(toml))
	if err != nil {
		t.Fatalf("含 ${ARCH} 占位符的描述应解析通过: %v", err)
	}
	if spec.Binary.URL != `https://example.com/demo-linux-${ARCH}.tar.gz` {
		t.Errorf("描述原文应保持模板不变: %q", spec.Binary.URL)
	}
	if spec.Binary.BinaryPath != `demo-linux-${ARCH}` {
		t.Errorf("描述原文应保持模板不变: %q", spec.Binary.BinaryPath)
	}
	// 安装计划按主机架构解析（dry-run 与任务执行共用同一份计划）
	app := &storedata.App{Ident: `multiarch`, Name: `MultiArch`, RepoKey: `local`, Version: `1.0.0`, Spec: toml}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `multiarch`})
	if err != nil {
		t.Fatalf("生成二进制安装计划失败: %v", err)
	}
	if plan.Binary == nil {
		t.Fatal("二进制计划应包含 Binary 段")
	}
	if !strings.Contains(plan.Binary.URL, `demo-linux-`+runtime.GOARCH+`.tar.gz`) || strings.Contains(plan.Binary.URL, `${ARCH}`) {
		t.Errorf("计划 URL 应按主机架构解析（GOARCH=%s）: %q", runtime.GOARCH, plan.Binary.URL)
	}
	if plan.Binary.BinaryPath != `demo-linux-`+runtime.GOARCH {
		t.Errorf("计划 BinaryPath 应按主机架构解析（GOARCH=%s）: %q", runtime.GOARCH, plan.Binary.BinaryPath)
	}
	// 预览步骤与计划同口径：展示解析后的地址
	steps := storeBinaryInstallPlan(spec)
	joined := strings.Join(steps, "\n")
	if !strings.Contains(joined, `demo-linux-`+runtime.GOARCH) || strings.Contains(joined, `${ARCH}`) {
		t.Errorf("预览应展示解析后的地址（GOARCH=%s）: %v", runtime.GOARCH, steps)
	}
}

// TestStoreBinaryArchPlaceholderReject ${ARCH} 不是路径穿越的免死金牌：
// 折叠成架构名片段后再校验，../ / 空白 / 段首尾点照旧拒绝
func TestStoreBinaryArchPlaceholderReject(t *testing.T) {
	cases := []struct {
		name        string
		binaryPath  string
		wantcontain string
	}{
		{`占位符前缀穿越`, `..${ARCH}/evil`, `安全相对路径`},
		{`占位符后空白`, `demo-linux-${ARCH} .`, `安全相对路径`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toml := `
type = "binary"
[binary]
url = "https://example.com/demo-linux-${ARCH}.tar.gz"
binary_path = "` + tc.binaryPath + `"
unit = "[Service]"
`
			_, err := ParseStoreApp([]byte(toml))
			if err == nil {
				t.Fatalf("binary_path=%q 应解析失败", tc.binaryPath)
			}
			if !strings.Contains(err.Error(), tc.wantcontain) {
				t.Errorf("错误信息 %q 未包含期望片段 %q", err.Error(), tc.wantcontain)
			}
		})
	}
}

// TestStoreBinaryArchPlaceholderWarning 用了 ${ARCH} 却没声明 arch 列表时，
// 安装计划应给出提示（无架构门禁兜底，未发布归档的架构上会以 404 收场）
func TestStoreBinaryArchPlaceholderWarning(t *testing.T) {
	toml := `
schema = "gopanel.store/v1"
ident = "noarchlist"
name = "NoArchList"
type = "binary"

[binary]
url = "https://example.com/demo-linux-${ARCH}.tar.gz"
binary_path = "demo-linux-${ARCH}"
unit = "[Service]\nExecStart=${BINARY}"
`
	app := &storedata.App{Ident: `noarchlist`, Name: `NoArchList`, RepoKey: `local`, Version: `1.0.0`, Spec: toml}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `noarchlist`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, `未声明 arch 列表`) {
		t.Errorf("计划警告应提示声明 arch 列表: %v", plan.Warnings)
	}
}

// TestParseStoreAppMultiTypes 多类型声明：数组共存 / 主类型 / HasType / 非法数组
func TestParseStoreAppMultiTypes(t *testing.T) {
	// docker + binary 共存：compose 与 [binary] 段同时合法
	spec, err := ParseStoreApp([]byte(`type = ["docker", "binary"]
compose = "services: {}"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "bin/demo"
unit = "[Service]\nExecStart=${BINARY}"
`))
	if err != nil {
		t.Fatalf("多类型共存解析失败: %v", err)
	}
	if spec.Type != StoreTypeDocker || len(spec.Types) != 2 {
		t.Fatalf("主类型/类型列表错误: type=%s types=%v", spec.Type, spec.Types)
	}
	if !spec.HasType(StoreTypeBinary) || !spec.HasType(StoreTypeDocker) {
		t.Fatalf("HasType 应同时命中 docker 与 binary: %v", spec.Types)
	}
	if spec.Binary == nil {
		t.Fatalf("多类型应用应保留 [binary] 段")
	}
	// 单值字符串仍兼容
	spec, err = ParseStoreApp([]byte(`type = "binary"
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "bin/demo"
unit = "[Service]\nExecStart=${BINARY}"
`))
	if err != nil {
		t.Fatalf("单值 binary 解析失败: %v", err)
	}
	if spec.Type != StoreTypeBinary || !spec.HasType(StoreTypeBinary) || spec.HasType(StoreTypeDocker) {
		t.Fatalf("单值 binary 类型错误: type=%s types=%v", spec.Type, spec.Types)
	}
	// 非法数组元素报错
	if _, err := ParseStoreApp([]byte(`type = ["docker", 123]`)); err == nil {
		t.Fatalf("非法类型数组应解析失败")
	}
	// 去重保序：重复声明只保留一次
	spec, err = ParseStoreApp([]byte(`type = ["binary", "binary"]
[binary]
url = "https://example.com/demo.tar.gz"
binary_path = "bin/demo"
unit = "[Service]\nExecStart=${BINARY}"
`))
	if err != nil || len(spec.Types) != 1 || spec.Types[0] != StoreTypeBinary {
		t.Fatalf("类型数组去重失败: types=%v err=%v", spec.Types, err)
	}
}

// TestStoreBinaryResolveVersion 二进制地址版本解析：
//   - 占位符 ${STORE_APP_VERSION} / 历史别名 ${VERSION} 优先整体替换；
//   - 无占位符时，显式选中版本形 tag 才改写写死的描述版本段（保留 v 前缀风格、
//     ReplaceAll 覆盖多次出现），未选 tag / 非版本 tag 原样返回。
func TestStoreBinaryResolveVersion(t *testing.T) {
	cases := []struct {
		name  string
		value string
		spec  string
		tag   string
		want  string
	}{
		// 占位符写法
		{`STORE_APP_VERSION 占位符按 tag 解析`, `https://r.example/d/${STORE_APP_VERSION}/app-${ARCH}.tar.gz`, `0.1.1`, `v0.2.0`, `https://r.example/d/v0.2.0/app-${ARCH}.tar.gz`},
		{`占位符无 tag 用描述版本`, `https://r.example/d/${STORE_APP_VERSION}/app.tar.gz`, `0.1.1`, ``, `https://r.example/d/0.1.1/app.tar.gz`},
		{`历史 VERSION 别名兼容`, `https://r.example/d/${VERSION}/app.tar.gz`, `0.1.1`, `v0.2.0`, `https://r.example/d/v0.2.0/app.tar.gz`},
		{`两种占位符同时出现`, `https://r.example/${VERSION}/${STORE_APP_VERSION}/a.tar.gz`, `0.1.1`, `v0.2.0`, `https://r.example/v0.2.0/v0.2.0/a.tar.gz`},
		// 硬编码版本改写（核心回归点：选了 tag 但地址写死描述版本）
		{`硬编码带 v 改写不重复前缀`, `https://r.example/d/v0.1.1/app-${ARCH}.tar.gz`, `0.1.1`, `v0.2.0`, `https://r.example/d/v0.2.0/app-${ARCH}.tar.gz`},
		{`硬编码不带 v 去掉 tag 前缀`, `https://r.example/d/0.1.1/app.tar.gz`, `0.1.1`, `v0.2.0`, `https://r.example/d/0.2.0/app.tar.gz`},
		{`描述版本带 v 也能改写`, `https://r.example/d/v0.1.1/app.tar.gz`, `v0.1.1`, `v0.2.0`, `https://r.example/d/v0.2.0/app.tar.gz`},
		{`多处版本全部改写保留各自前缀`, `https://r.example/v0.64.2/navidrome_0.64.2_linux-${ARCH}.tar.gz`, `0.64.2`, `v0.65.0`, `https://r.example/v0.65.0/navidrome_0.65.0_linux-${ARCH}.tar.gz`},
		// 发布 tag 段必须用平台 tag 原文（含 v）：share-go 描述写死 0.1.7（无 v），
		// 上游改用 v0.1.18 发版，归档挂在 v0.1.18 下，按无 v 拼 0.1.18 会 404。
		{`Release 下载段用平台 tag 的 v 前缀`, `https://cnb.cool/liuyi178/share-go/-/releases/download/0.1.7/share-go-server-linux-${ARCH}.tar.gz`, `0.1.7`, `v0.1.18`, `https://cnb.cool/liuyi178/share-go/-/releases/download/v0.1.18/share-go-server-linux-${ARCH}.tar.gz`},
		{`Release 下载段 tag 无 v 保持无 v`, `https://cnb.cool/o/r/-/releases/download/0.1.7/app-${ARCH}.tar.gz`, `0.1.7`, `0.1.18`, `https://cnb.cool/o/r/-/releases/download/0.1.18/app-${ARCH}.tar.gz`},
		{`GitHub Release 下载段同样保留 v`, `https://github.com/o/r/releases/download/v0.64.2/app_0.64.2_linux-${ARCH}.tar.gz`, `0.64.2`, `v0.65.0`, `https://github.com/o/r/releases/download/v0.65.0/app_0.65.0_linux-${ARCH}.tar.gz`},
		{`latest 滚动下载段不被版本号改写`, `https://cnb.cool/o/r/-/releases/latest/download/app_2.1.49-linux-${ARCH}.tar.gz`, `2.1.49`, `v2.1.50`, `https://cnb.cool/o/r/-/releases/latest/download/app_2.1.50-linux-${ARCH}.tar.gz`},
		{`binary_path 目录含版本也改写`, `app_0.3.0/bin/app`, `0.3.0`, `0.4.0`, `app_0.4.0/bin/app`},
		// 不改写：tag 与描述版本一致 / 未选 / 非版本 tag / 空地址
		{`tag 与描述版本同值不改写`, `https://r.example/d/v0.1.1/app.tar.gz`, `0.1.1`, `v0.1.1`, `https://r.example/d/v0.1.1/app.tar.gz`},
		{`tag 带 v 与描述同值不改写`, `https://r.example/d/v0.1.1/app.tar.gz`, `0.1.1`, `0.1.1`, `https://r.example/d/v0.1.1/app.tar.gz`},
		{`未选 tag 原样返回`, `https://r.example/d/v0.1.1/app.tar.gz`, `0.1.1`, ``, `https://r.example/d/v0.1.1/app.tar.gz`},
		{`latest 非版本 tag 不改写`, `https://r.example/d/v0.1.1/app.tar.gz`, `0.1.1`, `latest`, `https://r.example/d/v0.1.1/app.tar.gz`},
		{`dev 非版本 tag 不改写`, `https://r.example/d/0.1.1/app.tar.gz`, `0.1.1`, `dev`, `https://r.example/d/0.1.1/app.tar.gz`},
		{`空地址原样返回`, ``, `0.1.1`, `v0.2.0`, ``},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := storeBinaryResolveVersion(tc.value, tc.spec, tc.tag)
			if got != tc.want {
				t.Fatalf("版本解析不符: got=%s want=%s", got, tc.want)
			}
		})
	}
}

// TestBinaryInstallPlanUsesSelectedTag 端到端回归：商店描述 version 与下载地址
// 写死 0.3.0，用户从 CNB 实时 tag 列表选中 v0.4.0 后，安装计划的下载链接与
// binary_path 必须对齐到所选 tag，而不是继续用描述默认版本（用户报告的场景）。
func TestBinaryInstallPlanUsesSelectedTag(t *testing.T) {
	stubVersionTags(t, &StoreRepoTagsResult{
		Platform: `cnb`, Source: storeTagSourceGit,
		Tags: []StoreRepoTag{{Name: `v0.4.0`}, {Name: `v0.3.0`}},
	}, nil)
	specTOML := `
schema = "gopanel.store/v1"
type = "binary"
ident = "sshfs-go"
name = "sshfs-go"
version = "0.3.0"
repository = "https://cnb.cool/liuyi178/sshfs-go"

[binary]
url = "https://cnb.cool/liuyi178/sshfs-go/-/releases/download/v0.3.0/sshfs-go-linux-${ARCH}.tar.gz"
binary_path = "sshfs-go"
symlink = true
unit = "[Service]\nExecStart=${BINARY}"
`
	app := &storedata.App{
		Ident: `sshfs-go`, Name: `sshfs-go`, RepoKey: `official`, Version: `0.3.0`,
		Repository: `https://cnb.cool/liuyi178/sshfs-go`, Spec: specTOML,
	}
	spec, err := ParseStoreApp([]byte(app.Spec))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	plan, err := (&StoreService{}).buildBinaryInstallPlan(app, spec, &StoreApplyRequest{
		Ident: `sshfs-go`, Type: StoreTypeBinary, Version: `v0.4.0`,
	})
	if err != nil {
		t.Fatalf("生成二进制安装计划失败: %v", err)
	}
	wantURL := `https://cnb.cool/liuyi178/sshfs-go/-/releases/download/v0.4.0/sshfs-go-linux-` + runtime.GOARCH + `.tar.gz`
	if plan.Binary.URL != wantURL {
		t.Fatalf("下载链接未按所选 tag 改写: got=%s want=%s", plan.Binary.URL, wantURL)
	}
	if plan.Version != `v0.4.0` {
		t.Fatalf("安装记录版本应取所选 tag，实际 %s", plan.Version)
	}
}
