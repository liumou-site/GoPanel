package service

import (
	"strings"
	"testing"
)

// TestParseStoreAppRejectsScripts 规范不允许应用携带任何脚本：
// install / uninstall / upgrade 段非空应被明确拒绝，纯净描述正常通过。
func TestParseStoreAppRejectsScripts(t *testing.T) {
	base := "schema = \"gopanel.store/v1\"\nident = \"demo\"\nname = \"Demo\"\ncompose = \"services: {}\"\n"

	bad := []struct {
		name    string
		toml    string
		section string
	}{
		{`install 脚本`, base + "\n[install]\nscript = \"docker compose up -d\"\n", `install`},
		{`uninstall 脚本`, base + "\n[uninstall]\nscript = \"docker compose down\"\n", `uninstall`},
		{`upgrade 脚本`, base + "\n[upgrade]\nscript = \"true\"\n", `upgrade`},
		{`install 残留字段`, base + "\n[install]\ntimeout = 300\n", `install`},
		{`uninstall 残留字段`, base + "\n[uninstall]\nworking_dir = \".\"\n", `uninstall`},
	}
	for _, tc := range bad {
		if _, err := ParseStoreApp([]byte(tc.toml)); err == nil {
			t.Errorf("%s：携带脚本的应用描述应被拒绝", tc.name)
		} else if !strings.Contains(err.Error(), tc.section) {
			t.Errorf("%s：错误信息应指出违规段 %q，实际 %v", tc.name, tc.section, err)
		}
	}

	spec, err := ParseStoreApp([]byte(base))
	if err != nil {
		t.Fatalf("纯净描述不应被拒绝: %v", err)
	}
	if spec.Ident != `demo` {
		t.Fatalf("解析结果异常: %+v", spec)
	}
}
