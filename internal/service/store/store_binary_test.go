// store_binary_test.go 二进制应用类型（type = binary）的规格解析与校验测试。
// 注意：本文件属于 store 包，Windows 上整包编译受 internal/service/firewall
// 的 Linux-only 文件（forward_socat.go）影响，请在 Linux GOOS 下以
// `go vet` 或交叉编译验证（等价于测试文件编译通过）。
package service

import (
	"strings"
	"testing"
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

// TestStoreBinaryRenderUnit ${WORKDIR} / ${BINARY} 占位符替换 + EnvironmentFile 注入
func TestStoreBinaryRenderUnit(t *testing.T) {
	got := storeBinaryRenderUnit(
		`ExecStart=${BINARY} --dir ${WORKDIR}`,
		`/data/store/x/demo`,
		`/data/store/x/demo/bin/demo`,
	)
	if !strings.Contains(got, `/data/store/x/demo/bin/demo --dir /data/store/x/demo`) {
		t.Errorf("占位符未正确替换: %q", got)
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
	)
	if strings.Count(got, `EnvironmentFile=`) != 1 {
		t.Errorf("显式声明 EnvironmentFile 不应重复注入: %q", got)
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
