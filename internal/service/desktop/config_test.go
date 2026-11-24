// config_test.go [desktop] 连接参数：快捷配置不得覆盖用户自定义端口，保存前校验参数。
package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	desktopdata "cnb.cool/liumou178/GoPanel/internal/model/desktop"
)

func TestMergeDesktopConfigPreservesCustomPorts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, `config.toml`)
	content := "# 面板配置\n[desktop]\nenabled = true\ndisplay = \":0\"\n" +
		"vnc_addr = \"127.0.0.1:5901\"\nauto_start_vnc = true\n" +
		"guacd_addr = \"127.0.0.1:4822\"\n\n[other]\nkeep = true\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mergeDesktopConfig(path, defaultDesktopValues, true); err != nil {
		t.Fatalf("合并配置失败: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, `vnc_addr = "127.0.0.1:5901"`) {
		t.Fatalf("快捷配置不应覆盖用户自定义端口:\n%s", got)
	}
	if !strings.Contains(got, `[other]`) || !strings.Contains(got, `keep = true`) {
		t.Fatalf("其它段应原样保留:\n%s", got)
	}
}

func TestSaveConfigRejectsInvalidParams(t *testing.T) {
	cases := []desktopdata.ConfigUpdate{
		{Display: `0`, VNCAddr: `127.0.0.1:5900`, GuacdAddr: `127.0.0.1:4822`},
		{Display: `:0`, VNCAddr: `127.0.0.1`, GuacdAddr: `127.0.0.1:4822`},
		{Display: `:0`, VNCAddr: `127.0.0.1:0`, GuacdAddr: `127.0.0.1:4822`},
		{Display: `:0`, VNCAddr: `127.0.0.1:70000`, GuacdAddr: `127.0.0.1:4822`},
		{Display: `:0`, VNCAddr: `127.0.0.1:5900`, GuacdAddr: `127.0.0.1`},
		{Display: `:0`, VNCAddr: `127.0.0.1:5900`, GuacdAddr: `127.0.0.1:4822`, VNCAddrForGuacd: `bad`},
	}
	for i, in := range cases {
		if _, err := SaveConfig(in); err == nil {
			t.Fatalf("第 %d 组参数应校验失败: %+v", i, in)
		}
	}
}
