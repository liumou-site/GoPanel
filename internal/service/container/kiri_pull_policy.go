// kiri_pull_policy.go Kiri 镜像拉取的兼容安全策略。
//
// Kiri 在跟随镜像仓库返回的 HTTPS→HTTP 跳转时会校验目标主机：目标不在
// insecure-registries 中就拒绝拉取。Docker 对同一跳转通常可直接通过，所以
// 同一个 CCR 镜像会出现「Docker 能拉、Kiri 报 https to http」的差异。
//
// Kiri daemon 没有单独的重定向开关，面板只能在确认策略后把错误中明确出现
// 的目标主机追加到 insecure-registries。严格模式不自动做任何放宽，兼容模式
// 才追加并重试一次；策略本身保存在面板 KV，不写 daemon.json。
package container

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
)

// kiriRedirectPattern 匹配 Kiri 错误里的跳转目标：
// `... redirects to http://ccr-maz-xxx.cos.../docker/...: https to http, to a host ...`
var kiriRedirectPattern = regexp.MustCompile(`(?i)redirects to (http://[^/\s]+)`)

// pullImageWithKiriPolicy 在 Kiri + 兼容策略下自动放行 HTTPS→HTTP 跳转主机。
// 其它引擎、严格策略、非跳转错误都保持原有的一次拉取行为。
func pullImageWithKiriPolicy(ctx context.Context, cli *client.Client, target pullTarget, r pullProgress) error {
	err := pullImageOnce(ctx, cli, target, r)
	if err == nil {
		return nil
	}
	host, ok := kiriRedirectHost(err)
	if !ok {
		return err
	}
	// 按本次拉取实际连接的引擎判断，而不是默认引擎：聚合列表里对
	// Kiri 端点拉取时，即使默认引擎是 Docker 也要走兼容策略。
	if strings.Compare(containersettings.DetectRuntimeKind(cli.DaemonHost()), settingsdata.KindKiri) != 0 {
		return err
	}
	policy := containersettings.KiriSecurityPolicyGet()
	if strings.Compare(policy, containersettings.KiriSecurityPolicyCompatible) != 0 {
		r.Logf(`提示：当前 Kiri 安全策略为「%s」，未自动放行跳转主机 %s；`+
			`如确认该主机可信，可在「容器 → 配置 → Kiri 引擎配置」切换为「兼容」。`,
			containersettings.KiriSecurityPolicyLabel(policy), host)
		return err
	}
	added, cfg, aerr := containersettings.KiriAllowInsecureHost(host)
	if aerr != nil {
		r.Logf(`⚠ 按兼容策略自动放行跳转主机 %s 失败：%v`, host, aerr)
		return err
	}
	if !added {
		r.Logf(`⚠ 跳转主机 %s 已在不安全仓库列表中，Kiri 仍拒绝拉取；请检查配置是否已热加载`, host)
		return err
	}
	r.Logf(`已按兼容策略把跳转主机 %s 加入不安全仓库（当前 %d 条），重试拉取 %s`,
		host, len(cfg.InsecureRegistries), target.image)
	// Kiri 对 daemon.json 做热加载：写入后给文件监听一点时间，避免重试仍读到旧配置。
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return ctx.Err()
	}
	if retryErr := pullImageOnce(ctx, cli, target, r); retryErr != nil {
		return retryErr
	}
	r.Logf(`兼容策略重试成功：%s`, target.image)
	return nil
}

// kiriRedirectHost 从 Kiri 错误中提取 HTTPS→HTTP 跳转目标主机。
// 只接受错误里明确出现的 http:// 主机，且拒绝 userinfo，避免把任意文本写进配置。
func kiriRedirectHost(err error) (string, bool) {
	if err == nil {
		return ``, false
	}
	msg := err.Error()
	if !strings.Contains(strings.ToLower(msg), `https to http`) {
		return ``, false
	}
	match := kiriRedirectPattern.FindStringSubmatch(msg)
	if len(match) < 2 {
		return ``, false
	}
	u, perr := url.Parse(match[1])
	if perr != nil || strings.Compare(u.Scheme, `http`) != 0 || strings.Compare(u.Host, ``) == 0 || u.User != nil {
		return ``, false
	}
	return u.Host, true
}
