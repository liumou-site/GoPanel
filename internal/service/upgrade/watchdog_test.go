package upgrade

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePort(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{`12395`, 12395},
		{` 8080 `, 8080},
		{`0`, 0},
		{`70000`, 0},
		{`abc`, 0},
		{``, 0},
	}
	for _, tc := range cases {
		if got := parsePort(tc.raw); got != tc.want {
			t.Errorf(`parsePort(%q) = %d, want %d`, tc.raw, got, tc.want)
		}
	}
}

func TestScanConfigFlag(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{`-c`, `/tmp/a.toml`}, `/tmp/a.toml`},
		{[]string{`--config=/etc/b.toml`}, `/etc/b.toml`},
		{[]string{`-c=/etc/c.toml`}, `/etc/c.toml`},
		{[]string{`-p=8080`, `-c`, `/tmp/d.toml`}, `/tmp/d.toml`},
		{[]string{`-p=8080`}, ``},
		{[]string{`-c`}, ``},
	}
	for _, tc := range cases {
		if got := scanConfigFlag(tc.args); strings.Compare(got, tc.want) != 0 {
			t.Errorf(`scanConfigFlag(%v) = %q, want %q`, tc.args, got, tc.want)
		}
	}
}

func TestReadServerPortFromConfig(t *testing.T) {
	content := strings.Join([]string{
		`install_dir = "/opt/gopanel"`,
		``,
		`[server]`,
		`port = 12395         # 监听端口`,
		`tls_enable = true`,
		``,
		`[statistics]`,
		`port = 12400`,
		``,
	}, "\n")
	path := filepath.Join(t.TempDir(), `config.toml`)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readServerPortFromConfig(path); strings.Compare(got, `12395`) != 0 {
		t.Errorf(`[server].port = %q, want 12395（不得读到 [statistics] 段）`, got)
	}
	if got := readServerPortFromConfig(filepath.Join(t.TempDir(), `missing.toml`)); strings.Compare(got, ``) != 0 {
		t.Errorf(`缺失文件应返回空串，实际 %q`, got)
	}

	// 引号包裹的取值同样支持
	quoted := "[server]\nport = \"8081\"\n"
	quotedPath := filepath.Join(t.TempDir(), `quoted.toml`)
	if err := os.WriteFile(quotedPath, []byte(quoted), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readServerPortFromConfig(quotedPath); strings.Compare(got, `8081`) != 0 {
		t.Errorf(`引号包裹端口 = %q, want 8081`, got)
	}
}

func TestResolveWatchPort(t *testing.T) {
	t.Setenv(envServerPort, `18080`)
	t.Setenv(envConfigPath, filepath.Join(t.TempDir(), `no-such.toml`))
	if got := resolveWatchPort(); got != 18080 {
		t.Errorf(`环境变量端口优先: got %d, want 18080`, got)
	}

	t.Setenv(envServerPort, ``)
	t.Setenv(envConfigPath, ``)
	dir := t.TempDir()
	path := filepath.Join(dir, `config.toml`)
	if err := os.WriteFile(path, []byte("[server]\nport = 18081\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envConfigPath, path)
	if got := resolveWatchPort(); got != 18081 {
		t.Errorf(`配置文件端口: got %d, want 18081`, got)
	}

	// 彻底解析失败回退默认端口（宁可空转也不误回滚）
	t.Setenv(envConfigPath, filepath.Join(t.TempDir(), `missing.toml`))
	if got := resolveWatchPort(); got != watchFallbackPort {
		t.Errorf(`兜底端口: got %d, want %d`, got, watchFallbackPort)
	}
}

func TestWatchWindowSeconds(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{``, watchDefaultSeconds},
		{`abc`, watchDefaultSeconds},
		{`-5`, watchDefaultSeconds},
		{`10`, watchMinSeconds},
		{`5000`, watchMaxSeconds},
		{`60`, 60},
	}
	for _, tc := range cases {
		t.Setenv(envWatchSeconds, tc.raw)
		if got := watchWindowSeconds(); got != tc.want {
			t.Errorf(`watchWindowSeconds(%q) = %d, want %d`, tc.raw, got, tc.want)
		}
	}
}

func TestWatchDisabledByEnv(t *testing.T) {
	for _, raw := range []string{`1`, `true`, `on`, `yes`, `off`, `y`, `TRUE`} {
		t.Setenv(envWatchDisabled, raw)
		if !watchDisabledByEnv() {
			t.Errorf(`watchDisabledByEnv(%q) = false, want true`, raw)
		}
	}
	for _, raw := range []string{``, `0`, `no`, `disabled-no`} {
		t.Setenv(envWatchDisabled, raw)
		if watchDisabledByEnv() {
			t.Errorf(`watchDisabledByEnv(%q) = true, want false`, raw)
		}
	}
}
