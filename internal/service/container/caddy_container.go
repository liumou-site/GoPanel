// caddy_container.go 定位「本实例的 Caddy 容器」。
//
// 面板的容器管理（docker.sock 全局视角）能看到宿主机上所有容器；
// 当同一台宿主机存在多个 GoPanel / Caddy 实例（多个 compose project）时，
// 需要精确识别「属于当前编排项目的 Caddy 容器」，供后续站点纳管 /
// 配置重载等动作使用。
//
// 定位规则（默认使用当前机制，精确指定可覆盖）：
//  1. 精确指定：环境变量 GOPANEL_CADDY_CONTAINER（容器名或 ID）非空时，
//     直接按容器名/ID 全局匹配，不限定 project —— 显式指定即完全信任；
//  2. 默认机制：在指定 compose project 内，按角色标签
//     com.gopanel.role=caddy 匹配（用户自行编排 caddy 服务时打上该标签）。
//     同 project 内出现多个候选时报错，要求精确指定，避免误选。
package container

import (
	"fmt"
	"os"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// Caddy 容器角色标签（compose 的 caddy 服务打此标签，供面板精确识别）。
const (
	roleLabelKey   = `com.gopanel.role`
	roleLabelCaddy = `caddy`
	// 精确指定环境变量：容器名或 ID（面板进程 env，不是 caddy 容器的 env）。
	envExplicitCaddy = `GOPANEL_CADDY_CONTAINER`
)

// 匹配方式（结果里 MatchVia 取值）。
const (
	matchExplicit = `explicit` // 环境变量精确指定
	matchLabel    = `label`    // project 内角色标签匹配（默认机制）
)

// CaddyContainer 定位到的 Caddy 容器。
type CaddyContainer struct {
	ID       string `json:"id"`        // 容器 ID
	Name     string `json:"name"`      // 容器名（不含 / 前缀）
	Project  string `json:"project"`   // 所属 compose project（精确指定时可能为空）
	State    string `json:"state"`     // 容器状态（running/exited 等）
	Status   string `json:"status"`    // 人类可读状态描述
	Image    string `json:"image"`     // 镜像名
	MatchVia string `json:"match_via"` // 匹配方式：explicit / label
}

// FindCaddyContainer 定位当前面板的 Caddy 容器。
// project 为所属 compose project 名（默认机制按它过滤；精确指定时忽略）。
func (s *Service) FindCaddyContainer(project string) (*CaddyContainer, error) {
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	cli, err := s.Client()
	if err != nil {
		return nil, err
	}
	defer func() { _ = cli.Close() }()
	containers, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		logger.Error(`查询容器列表失败`, zap.Error(err))
		return nil, err
	}
	return pickCaddy(containers.Items, project)
}

// pickCaddy 从容器列表中选择 Caddy 容器（纯逻辑，便于单测）。
func pickCaddy(items []container.Summary, project string) (*CaddyContainer, error) {
	// 1. 精确指定：GOPANEL_CADDY_CONTAINER（容器名/ID），全局匹配、不限定 project。
	if explicit := strings.TrimSpace(os.Getenv(envExplicitCaddy)); strings.Compare(explicit, ``) != 0 {
		for _, c := range items {
			name := containerNameOf(c)
			if strings.Compare(name, explicit) == 0 || strings.Compare(c.ID, explicit) == 0 {
				return caddyContainerOf(c, project, matchExplicit), nil
			}
		}
		return nil, fmt.Errorf(`GOPANEL_CADDY_CONTAINER 精确指定的容器不存在: %s`, explicit)
	}

	// 2. 默认机制：project 内按角色标签匹配。
	var byLabel []int
	for i, c := range items {
		if strings.Compare(c.Labels[composeLabelProject], project) != 0 {
			continue // 只认本 project 的容器（多实例隔离的关键）
		}
		if strings.Compare(c.Labels[roleLabelKey], roleLabelCaddy) == 0 {
			byLabel = append(byLabel, i)
		}
	}

	if len(byLabel) > 0 {
		if len(byLabel) > 1 {
			return nil, fmt.Errorf(
				`project %q 下存在 %d 个 com.gopanel.role=caddy 容器，无法确定目标，请设置 GOPANEL_CADDY_CONTAINER 精确指定`, project, len(byLabel))
		}
		c := items[byLabel[0]]
		return caddyContainerOf(c, project, matchLabel), nil
	}

	return nil, fmt.Errorf(`project %q 下未找到 Caddy 容器（无 com.gopanel.role=caddy 标签）`, project)
}

// containerNameOf 取容器名（Names 首项去掉 / 前缀）。
func containerNameOf(c container.Summary) string {
	if len(c.Names) == 0 {
		return ``
	}
	return strings.TrimPrefix(c.Names[0], `/`)
}

// caddyContainerOf 组装定位结果。
func caddyContainerOf(c container.Summary, project, via string) *CaddyContainer {
	return &CaddyContainer{
		ID:       c.ID,
		Name:     containerNameOf(c),
		Project:  project,
		State:    string(c.State),
		Status:   c.Status,
		Image:    c.Image,
		MatchVia: via,
	}
}
