// github_accel_test.go GitHub 加速设置归一化与默认值单测（纯函数，不依赖数据库）。
package store

import (
	"strings"
	"testing"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
)

// TestNormalizeGithubAccelSettings 非法镜像与越界数值收敛到默认值。
func TestNormalizeGithubAccelSettings(t *testing.T) {
	cfg := &settingsstore.GithubAccelSettings{
		MirrorAPIURL:           `http://plain.example/list`,
		Mirrors:                []string{`https://ok.example/`, `http://plain.example/`, `https://user:pass@bad.example/`},
		ProbeIntervalMinutes:   -1,
		DownloadTimeoutSeconds: 1,
	}
	settingsstore.NormalizeGithubAccelSettings(cfg)
	if strings.Compare(cfg.MirrorAPIURL, settingsstore.DefaultMirrorAPIURL) != 0 {
		t.Errorf("非法节点 API 应回退默认，实际 %q", cfg.MirrorAPIURL)
	}
	if len(cfg.Mirrors) != 1 || strings.Compare(cfg.Mirrors[0], `https://ok.example/`) != 0 {
		t.Errorf("非法镜像应剔除，实际 %v", cfg.Mirrors)
	}
	if cfg.ProbeIntervalMinutes != settingsstore.DefaultProbeIntervalMinutes ||
		cfg.DownloadTimeoutSeconds != settingsstore.DefaultDownloadTimeoutSeconds {
		t.Errorf("越界数值应回退默认，实际 %+v", cfg)
	}
}

// TestDefaultGithubAccelSettings 默认镜像来自本地实测，不被调用方改写共享切片。
func TestDefaultGithubAccelSettings(t *testing.T) {
	first := settingsstore.DefaultGithubAccelSettings()
	first.Mirrors[0] = `changed`
	second := settingsstore.DefaultGithubAccelSettings()
	if strings.Compare(second.Mirrors[0], `changed`) == 0 {
		t.Fatal(`默认镜像列表应返回副本`)
	}
	if len(second.Mirrors) == 0 || !second.Enabled {
		t.Fatalf("默认设置不完整: %+v", second)
	}
}
