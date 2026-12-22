// envfile_test.go .env 统一规范的解析 / 合并 / 引号处理测试。
package envfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMergePreservesCommentsAndUnknownKeys(t *testing.T) {
	existing := "# 手工加的注释\nDB_HOST=127.0.0.1\nEXTRA_KEY=keep-me\n\n# 尾部注释\n"
	out, written := Merge(existing, map[string]string{
		`DB_HOST`:  `127.0.0.1`, // 值未变化：原样保留
		`DB_PORT`:  `5432`,      // 新增：追加到末尾
		`APP_NAME`: `demo`,      // 新增
	})
	for _, want := range []string{`# 手工加的注释`, `EXTRA_KEY=keep-me`, `# 尾部注释`, `DB_PORT=5432`, `APP_NAME=demo`} {
		if !strings.Contains(out, want) {
			t.Errorf(`合并结果缺少 %q：\n%s`, want, out)
		}
	}
	if strings.Count(out, `DB_HOST=`) != 1 {
		t.Errorf(`同名键应只出现一次：\n%s`, out)
	}
	if len(written) != 2 || strings.Compare(written[0], `APP_NAME`) != 0 || strings.Compare(written[1], `DB_PORT`) != 0 {
		t.Errorf(`written 应为新增的两个键（升序），实际 %v`, written)
	}
}

func TestMergeOverwritesInPlace(t *testing.T) {
	existing := "A=1\nB=2\nC=3\n"
	out, written := Merge(existing, map[string]string{`B`: `20`})
	if strings.Compare(out, "A=1\nB=20\nC=3\n") != 0 {
		t.Errorf(`同名键应就地覆盖并保持顺序，实际：%q`, out)
	}
	if len(written) != 1 || strings.Compare(written[0], `B`) != 0 {
		t.Errorf(`written 应为 [B]，实际 %v`, written)
	}
}

func TestParseAndLookup(t *testing.T) {
	content := "# 注释\nexport FOO=bar\nBAR = \"a b\"\nQUOTED='x y'\nEMPTY=\n"
	if v, ok := Lookup(content, `FOO`); !ok || strings.Compare(v, `bar`) != 0 {
		t.Errorf(`export 前缀应被兼容，实际 %q ok=%v`, v, ok)
	}
	if v, _ := Lookup(content, `BAR`); strings.Compare(v, `a b`) != 0 {
		t.Errorf(`双引号值应去引号，实际 %q`, v)
	}
	if v, _ := Lookup(content, `QUOTED`); strings.Compare(v, `x y`) != 0 {
		t.Errorf(`单引号值应去引号，实际 %q`, v)
	}
	if v, ok := Lookup(content, `EMPTY`); !ok || strings.Compare(v, ``) != 0 {
		t.Errorf(`空值应可读取，实际 %q ok=%v`, v, ok)
	}
	if keys := Keys(content); len(keys) != 4 {
		t.Errorf(`应解析出 4 个键，实际 %v`, keys)
	}
}

func TestQuoteRoundTrip(t *testing.T) {
	for _, value := range []string{``, `plain`, `127.0.0.1`, `a b`, `p#ss`, `say "hi"`, `p\wd`, "line1\nline2", `p@ss$word`, `a$$b`, `\$HOME`} {
		got := Unquote(Quote(value))
		if strings.Compare(got, value) != 0 {
			t.Errorf(`Quote/Unquote 往返失败：%q → %q`, value, got)
		}
	}
	if strings.Compare(Quote(`plain`), `plain`) != 0 {
		t.Errorf(`普通值不应加引号，实际 %q`, Quote(`plain`))
	}
	if strings.Compare(Quote(`p@ss$word`), `"p@ss\$word"`) != 0 {
		t.Errorf(`含 $ 的值应做 compose / systemd 兼容转义，实际 %q`, Quote(`p@ss$word`))
	}
	if !strings.HasPrefix(Quote(`a b`), `"`) {
		t.Errorf(`含空格的值应加引号，实际 %q`, Quote(`a b`))
	}
}

func TestUnquoteComposeDollarEscapes(t *testing.T) {
	cases := map[string]string{
		`"p@ss$$word"`: `p@ss$word`,
		`"p@ss\$word"`: `p@ss$word`,
		`"say \"hi\""`: `say "hi"`,
		`"p\\wd"`:      `p\wd`,
		`'p@ss$word'`:  `p@ss$word`,
	}
	for raw, want := range cases {
		if got := Unquote(raw); strings.Compare(got, want) != 0 {
			t.Errorf(`Unquote(%s) = %q，期望 %q`, raw, got, want)
		}
	}
}

func TestMergeRewritesLegacyUnescapedDollar(t *testing.T) {
	existing := "A=\"p@ss$word\"\nB='p@ss$word'\nC=\"p@ss$$word\"\nD=p@ss$word\n"
	out, written := Merge(existing, map[string]string{
		`A`: `p@ss$word`,
		`B`: `p@ss$word`,
		`C`: `p@ss$word`,
		`D`: `p@ss$word`,
	})
	want := "A=\"p@ss\\$word\"\nB='p@ss$word'\nC=\"p@ss$$word\"\nD=\"p@ss\\$word\"\n"
	if strings.Compare(out, want) != 0 {
		t.Fatalf("旧不安全写法应被重写为 compose 安全格式：\n got: %q\nwant: %q", out, want)
	}
	if len(written) != 2 || written[0] != `A` || written[1] != `D` {
		t.Fatalf("仅不安全行应记为写入，实际 %v", written)
	}
	// 结果再次合并应保持不变（幂等）
	again, againWritten := Merge(out, map[string]string{`A`: `p@ss$word`, `B`: `p@ss$word`, `C`: `p@ss$word`, `D`: `p@ss$word`})
	if strings.Compare(again, out) != 0 || len(againWritten) != 0 {
		t.Fatalf("修复后应幂等：out=%q written=%v", again, againWritten)
	}
}

func TestBuildManualIdempotent(t *testing.T) {
	first := BuildManual(`FOO=bar`)
	if !strings.Contains(first, `FOO=bar`) || !strings.Contains(first, ManualMark) {
		t.Errorf(`首次生成应同时包含说明头与用户内容：\n%s`, first)
	}
	if second := BuildManual(first); strings.Compare(second, first) != 0 {
		t.Errorf(`重复生成不应重复写入说明头：\n%s`, second)
	}
	if strings.Compare(strings.TrimSpace(BuildManual(``)), ``) == 0 {
		t.Error(`空内容也应生成说明头`)
	}
}

func TestWriteFileAndExample(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, FileName)
	if _, err := WriteFile(envPath, `EXISTING=1`, map[string]string{`NEW`: `2`}); err != nil {
		t.Fatalf(`写入 .env 失败: %v`, err)
	}
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf(`读取 .env 失败: %v`, err)
	}
	if strings.Compare(string(data), "EXISTING=1\nNEW=2\n") != 0 {
		t.Errorf(`.env 内容不符：%q`, string(data))
	}
	// Windows 不支持 Unix 权限位，跳过权限断言（行为由 Linux CI 覆盖）
	if strings.Compare(runtime.GOOS, "windows") != 0 {
		if info, _ := os.Stat(envPath); info.Mode().Perm() != 0o600 {
			t.Errorf(`.env 权限应为 0600，实际 %v`, info.Mode().Perm())
		}
	}

	examplePath := filepath.Join(dir, ExampleFileName)
	created, err := WriteExample(examplePath, map[string]string{`B`: `x`, `A`: `y`, ``: `skip`})
	if err != nil || !created {
		t.Fatalf(`生成 .env.example 失败: %v created=%v`, err, created)
	}
	example, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf(`读取 .env.example 失败: %v`, err)
	}
	if strings.Compare(string(example), ExampleHeader+"\n# 真实值见同目录 "+FileName+"（明文），本文件仅用于说明需要哪些变量\nA=\nB=\n") != 0 {
		t.Errorf(`.env.example 内容不符：\n%s`, string(example))
	}
	// 已存在时不覆盖
	if created, _ := WriteExample(examplePath, map[string]string{`C`: `z`}); created {
		t.Error(`.env.example 已存在时不应覆盖`)
	}
}

func TestValidateMaxBytes(t *testing.T) {
	if err := Validate(strings.Repeat(`a`, MaxBytes)); err != nil {
		t.Errorf(`边界大小不应报错: %v`, err)
	}
	if err := Validate(strings.Repeat(`a`, MaxBytes+1)); err == nil {
		t.Error(`超限应报错`)
	}
}
