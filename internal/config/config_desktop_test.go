// config_desktop_test.go [desktop] 段的 guacd 视角地址：留空不落默认值、
// 显式值去空白后生效、非法值 fail-fast、环境变量能接线。
//
// 「留空保持留空」是这一组里最重要的一条：它代表「沿用 vnc_addr」，
// 一旦在这里被 fallback 写成具体地址，配置里就会出现第二份事实来源
// （改了 vnc_addr 却不生效的经典形状）。
package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// validateDesktopOnly 只跑 [desktop] 段的校验（其余段与本组用例无关）。
func validateDesktopOnly(t *testing.T, d Desktop) (Desktop, error) {
	t.Helper()
	err := validateDesktop(&d)
	return d, err
}

func TestValidateDesktopGuacdViewAddr(t *testing.T) {
	t.Run(`留空保持留空`, func(t *testing.T) {
		d, err := validateDesktopOnly(t, Desktop{Display: `:0`, VNCAddr: `127.0.0.1:5900`})
		if err != nil {
			t.Fatalf(`校验失败: %v`, err)
		}
		if strings.Compare(d.VNCAddrForGuacd, ``) != 0 {
			t.Fatalf(`留空不该被写成默认值，实际 %q`, d.VNCAddrForGuacd)
		}
	})

	t.Run(`显式值去空白后生效`, func(t *testing.T) {
		d, err := validateDesktopOnly(t, Desktop{
			Display:         `:0`,
			VNCAddr:         `127.0.0.1:5900`,
			VNCAddrForGuacd: `  172.17.0.1:5900  `,
		})
		if err != nil {
			t.Fatalf(`校验失败: %v`, err)
		}
		if strings.Compare(d.VNCAddrForGuacd, `172.17.0.1:5900`) != 0 {
			t.Fatalf(`去空白后应为 172.17.0.1:5900，实际 %q`, d.VNCAddrForGuacd)
		}
		if strings.Compare(d.VNCAddr, `127.0.0.1:5900`) != 0 {
			t.Fatalf(`面板视角地址不该被改动，实际 %q`, d.VNCAddr)
		}
	})

	t.Run(`缺端口直接拒绝`, func(t *testing.T) {
		_, err := validateDesktopOnly(t, Desktop{
			Display:         `:0`,
			VNCAddr:         `127.0.0.1:5900`,
			VNCAddrForGuacd: `172.17.0.1`,
		})
		if err == nil || !strings.Contains(err.Error(), `vnc_addr_for_guacd`) {
			t.Fatalf(`应报 desktop.vnc_addr_for_guacd 非法，实际 %v`, err)
		}
	})
}

// TestLoadDesktopGuacdViewAddrEnv 环境变量必须真正接上线（改配置不生效的第二常见形状）。
func TestLoadDesktopGuacdViewAddrEnv(t *testing.T) {
	t.Setenv(`GOPANEL_DB_TYPE`, `sqlite`)
	t.Setenv(EnvDBDatabase, filepath.Join(t.TempDir(), `gopanel.db`))
	t.Setenv(`GOPANEL_DESKTOP_VNC_ADDR_FOR_GUACD`, `172.17.0.1:5900`)

	cfg, err := Load(filepath.Join(t.TempDir(), `not-exist.toml`))
	if err != nil {
		t.Fatalf(`加载失败: %v`, err)
	}
	if strings.Compare(cfg.Desktop.VNCAddrForGuacd, `172.17.0.1:5900`) != 0 {
		t.Fatalf(`GOPANEL_DESKTOP_VNC_ADDR_FOR_GUACD 未生效: %q`, cfg.Desktop.VNCAddrForGuacd)
	}
}
