// store_spec_binary_test.go 二进制应用描述的 version_arg 解析与校验单测。
//
// version_arg 会被直接作为参数交给应用可执行文件执行（不经 shell），因此
// 解析期必须把它限制成单个安全 token：空白会让「单参数」语义变成多参数，
// 引号与 shell 元字符则给了描述作者拼接命令的余地。
package service

import (
	"strings"
	"testing"
)

func TestNormalizeStoreBinaryVersionArg(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: `未声明`, raw: ``, want: ``},
		{name: `仅空白`, raw: `   `, want: ``},
		{name: `短参数`, raw: `-v`, want: `-v`},
		{name: `长参数`, raw: `--version`, want: `--version`},
		{name: `子命令`, raw: `version`, want: `version`},
		{name: `前后空白归一`, raw: `  -v  `, want: `-v`},
		{name: `等号写法`, raw: `--format=short`, want: `--format=short`},
		{name: `含空格拒绝`, raw: `-v --verbose`, wantErr: true},
		{name: `含引号拒绝`, raw: `-v"`, wantErr: true},
		{name: `命令拼接拒绝`, raw: `-v;rm -rf /`, wantErr: true},
		{name: `管道拒绝`, raw: `-v|cat`, wantErr: true},
		{name: `超长拒绝`, raw: strings.Repeat(`a`, storeBinaryVersionArgMaxLen+1), wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := normalizeStoreBinaryVersionArg(c.raw)
			if c.wantErr {
				if err == nil {
					t.Fatalf(`期望校验失败，实际得到 %q`, got)
				}
				return
			}
			if err != nil {
				t.Fatalf(`不期望报错: %v`, err)
			}
			if strings.Compare(got, c.want) != 0 {
				t.Fatalf(`取值不符：got %q want %q`, got, c.want)
			}
		})
	}
}

// TestParseStoreBinaryVersionArg 描述解析层：version_arg 落进 StoreBinary，
// 非法取值在解析期就拒绝（不等到安装 / 探测时才失败）。
func TestParseStoreBinaryVersionArg(t *testing.T) {
	source := `
schema = "gopanel.store/v1"
ident = "sshfs-go"
name = "sshfs-go"
version = "0.4.1"
type = "binary"

[binary]
url = "https://example.com/sshfs-go-linux-amd64.tar.gz"
binary_path = "sshfs-go"
version_arg = "-v"
unit = """
[Service]
ExecStart=${BINARY}
"""
`
	spec, err := ParseStoreApp([]byte(source))
	if err != nil {
		t.Fatalf(`解析失败: %v`, err)
	}
	if spec.Binary == nil || strings.Compare(spec.Binary.VersionArg, `-v`) != 0 {
		t.Fatalf(`version_arg 未解析: %+v`, spec.Binary)
	}

	bad := strings.Replace(source, `version_arg = "-v"`, `version_arg = "-v --verbose"`, 1)
	if _, err := ParseStoreApp([]byte(bad)); err == nil {
		t.Fatalf(`含空格的 version_arg 应在解析期被拒绝`)
	}
}
