// compose_create_options_test.go 创建编排变量校验与 .env 落盘单测（不触 Docker）。
package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/service/envfile"
)

func TestNormalizeComposeVariables(t *testing.T) {
	if got, err := normalizeComposeVariables(nil); err != nil || got != nil {
		t.Fatalf("nil 变量应原样返回 nil: got=%v err=%v", got, err)
	}
	got, err := normalizeComposeVariables(map[string]string{
		` TLS_KEY_FILE `: `/data/certs/key.pem`,
		`PORT`:           `8080`,
		`   `:            `ignored`,
	})
	if err != nil {
		t.Fatalf("合法变量不应报错: %v", err)
	}
	if got[`TLS_KEY_FILE`] != `/data/certs/key.pem` || got[`PORT`] != `8080` || len(got) != 2 {
		t.Fatalf("变量归一结果不符: %#v", got)
	}
	// 空键全部忽略后返回 nil
	if got, err := normalizeComposeVariables(map[string]string{` `: `x`}); err != nil || got != nil {
		t.Fatalf("空键应被忽略: got=%v err=%v", got, err)
	}
}

func TestNormalizeComposeVariablesRejectsInvalidName(t *testing.T) {
	for _, name := range []string{`1ABC`, `A-B`, `A B`, "A\nB", `变量`} {
		if _, err := normalizeComposeVariables(map[string]string{name: `x`}); err == nil {
			t.Fatalf("非法变量名 %q 应报错", name)
		}
	}
}

func TestNormalizeComposeVariablesSizeLimit(t *testing.T) {
	huge := strings.Repeat(`a`, envfile.MaxBytes+1)
	if _, err := normalizeComposeVariables(map[string]string{`BIG`: huge}); err == nil {
		t.Fatalf("超过 .env 大小上限应报错")
	}
}

func TestWriteComposeCreateVars(t *testing.T) {
	if err := writeComposeCreateVars(`no-vars-test`, nil); err != nil {
		t.Fatalf("无变量时不应写入: %v", err)
	}
	if _, err := os.Stat(envfile.ManualEnvPath(composeCustomDir(`no-vars-test`))); !os.IsNotExist(err) {
		t.Fatalf("无变量时不应创建 .env: %v", err)
	}

	project := `vars-write-test`
	dir := composeCustomDir(project)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	vars := map[string]string{
		`TLS_KEY_FILE`: `/data/certs/key.pem`,
		`PORT`:         `8080`,
		`GREETING`:     `hello world`,
		`PASSWORD`:     `p@ss$word`,
	}
	if err := writeComposeCreateVars(project, vars); err != nil {
		t.Fatalf("写入变量失败: %v", err)
	}
	envPath := envfile.ManualEnvPath(dir)
	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatalf("应生成 .env: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf(".env 权限应为 0600，实际 %v", info.Mode().Perm())
	}
	// #nosec G304 -- 测试内路径由临时项目目录派生
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		envfile.ManualMark,
		`TLS_KEY_FILE=/data/certs/key.pem`,
		`PORT=8080`,
		`GREETING="hello world"`,
		`PASSWORD="p@ss\$word"`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf(".env 缺少 %q:\n%s", want, content)
		}
	}
	if got, ok := envfile.Lookup(content, `PASSWORD`); !ok || strings.Compare(got, `p@ss$word`) != 0 {
		t.Fatalf("读取变量值应与填报一致，实际 %q ok=%v", got, ok)
	}
	examplePath := filepath.Join(dir, envfile.ExampleFileName)
	// #nosec G304 -- 测试内固定模板文件
	example, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("应生成 .env.example: %v", err)
	}
	if strings.Contains(string(example), `/data/certs/key.pem`) {
		t.Fatalf(".env.example 不应含真实值:\n%s", example)
	}
	for _, key := range []string{`TLS_KEY_FILE=`, `PORT=`, `GREETING=`} {
		if !strings.Contains(string(example), key) {
			t.Fatalf(".env.example 缺少键 %q:\n%s", key, example)
		}
	}
}
