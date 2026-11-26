// store_github_mirror_probe.go 设置页主动测速入口（不走缓存）。
package service

import (
	"context"
	"strings"

	settingsstore "cnb.cool/liumou178/GoPanel/internal/model/settings/store"
)

// githubAccelProbeTarget 测速用的小型 release 资产（HEAD 请求，不下载正文）。
const githubAccelProbeTarget = `https://github.com/BurntSushi/ripgrep/releases/download/14.1.0/ripgrep-14.1.0-x86_64-unknown-linux-musl.tar.gz`

// GithubAccelProbeTarget 返回设置页测速使用的固定 release 资产地址。
func GithubAccelProbeTarget() string {
	return githubAccelProbeTarget
}

// ForceGithubMirrorProbe 主动清缓存后重新测速，供设置页「测试测速」按钮调用。
func ForceGithubMirrorProbe(ctx context.Context, cfg settingsstore.GithubAccelSettings) []settingsstore.MirrorProbeResult {
	key := githubAccelProbeTarget + `|` + strings.Join(cfg.Mirrors, `,`) + `|` + cfg.MirrorAPIURL
	githubMirrorCacheMu.Lock()
	delete(githubMirrorCache, key)
	githubMirrorCacheMu.Unlock()
	return rankedGithubMirrors(ctx, githubAccelProbeTarget, cfg)
}
