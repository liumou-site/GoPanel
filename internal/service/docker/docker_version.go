// docker_version.go Docker 引擎版本的读取、解析与比较。
//
// 为什么需要它：daemon.json 里的配置项是**随版本生长与消亡**的 ——
// `bridge-accept-fwmark` 在 29.0 才出现，`api-cors-header` 在 28.0 已被移除。
// 面板若不分版本地下发配置，就会造出两种坏现场：
//
//   - 在 26 版本上写 29 才支持的选项 → dockerd 报「未知字段」，Docker 起不来；
//   - 在 29 版本上继续写 26 已废弃的选项 → 轻则告警日志刷屏，重则被拒。
//
// 两者的共同点是：**都不该等到重启之后才告诉用户**。判断依据只有一个 ——
// 当前引擎到底是哪个版本。本文件负责把版本号读出来、解析成可比较的形态。
package docker

import (
	"fmt"
	"strconv"
	"strings"

	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// MinSupportedVersion 面板支持的最低 Docker 引擎版本。
//
// 26.0：IPv6 相关的网络行为（ip6tables 默认开启、ULA 前缀自动分配）都在 27
// 定型，26 是本面板敢于「按版本下发配置」的起点。低于它的引擎，配置项的
// 版本边界无法可靠判断 —— 与其给出可能是错的结论，不如明确不支持。
const MinSupportedVersion = 26

// DockerVersion 引擎版本（Major.Minor 两段即可判断配置项的引入 / 废弃边界）。
//
// 只保留两段：Docker 的 daemon.json 选项按 x.y 发布，补丁号不影响字段的
// 有无。把补丁号一并带着，只会让比较逻辑多一段永远不参与判断的信息。
type DockerVersion struct {
	// Major 主版本号（如 26）
	Major int
	// Minor 次版本号（如 1）
	Minor int
	// Raw 引擎上报的原始版本串（如 `26.1.3`，解析失败时保留原文便于排查）
	Raw string
}

// String 版本的展示文本（`26.1`）
func (v DockerVersion) String() string {
	if v.Raw != "" && v.Major == 0 {
		return v.Raw
	}
	return fmt.Sprintf(`%d.%d`, v.Major, v.Minor)
}

// AtLeast 判断本版本是否不低于 (major, minor)。
//
// 比较口径：先比主版本、再比次版本；补丁号不参与（见 DockerVersion 注释）。
func (v DockerVersion) AtLeast(major, minor int) bool {
	if v.Major != major {
		return v.Major > major
	}
	return v.Minor >= minor
}

// Known 版本是否解析成功（解析失败时不能拿它做判断）
func (v DockerVersion) Known() bool { return v.Major > 0 }

// parseDockerVersion 解析引擎版本串为 (Major, Minor)。
//
// 兼容三种真实上报形态：
//   - `26.1.3`（社区版常见）；
//   - `26.1.3+dfsg1`（发行版打包的后缀）；
//   - `v26.1.3`（部分工具带前缀）。
//
// 解析不出主版本时返回零值 + 错误，调用方须**如实标注「版本未知」**，
// 而不是默认放行或默认拒绝 —— 前者会写坏配置，后者会把能用的引擎拦在门外。
func parseDockerVersion(raw string) (DockerVersion, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, `v`)
	if text == "" {
		return DockerVersion{}, fmt.Errorf(`版本号为空`)
	}
	// 截掉 `-rc1` / `+dfsg1` / 空格后缀等非版本主体
	if idx := strings.IndexAny(text, `-+ `); idx >= 0 {
		text = text[:idx]
	}
	parts := strings.Split(text, `.`)
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return DockerVersion{Raw: raw}, fmt.Errorf(`无法解析 Docker 版本: %s`, raw)
	}
	version := DockerVersion{Major: major, Raw: raw}
	if len(parts) > 1 {
		if minor, mErr := strconv.Atoi(parts[1]); mErr == nil {
			version.Minor = minor
		}
	}
	return version, nil
}

// EngineVersionString 读取引擎版本原始串（`docker version` 里的 Server Version）。
//
// 引擎不可达时返回空串与错误：调用方据此标注「版本未知」，不做版本判断。
func (s *Service) EngineVersionString() (string, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return ``, err
	}
	defer func() { _ = cli.Close() }()
	res, err := cli.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		logger.Warn(`查询 Docker 版本失败，无法做配置项版本校验`, zap.Error(err))
		return ``, err
	}
	return res.Version, nil
}

// EngineVersion 读取并解析引擎版本；任一步失败都返回错误（不做兜底猜测）。
func (s *Service) EngineVersion() (DockerVersion, error) {
	raw, err := s.EngineVersionString()
	if err != nil {
		return DockerVersion{}, err
	}
	return parseDockerVersion(raw)
}

// checkMinVersion 校验引擎版本是否达到面板的最低要求。
//
// 返回 nil 的两种情况要分清：
//   - 版本已知且 ≥ 26.0：合格；
//   - 版本读不到（引擎不可达 / 解析失败）：**不拦**。配置页在引擎未就绪时
//     仍要能编辑，此时给「未知」提示而不是硬拦，把判断权留给用户。
func checkMinVersion(v DockerVersion, known bool) error {
	if !known {
		return nil
	}
	if v.AtLeast(MinSupportedVersion, 0) {
		return nil
	}
	return fmt.Errorf(`当前 Docker 版本 %s 低于面板支持的最低版本 %d.0，`+
		`配置项版本边界无法可靠判断，请先升级 Docker`, v.String(), MinSupportedVersion)
}
