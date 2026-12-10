package servicemgr

// container_select.go 服务容器候选匹配与选中策略。
//
// 同一服务存在多个容器实例（如两个 NGINX 容器）时：
//   - matchContainers 返回全部候选；
//   - 默认选中 host 网络运行中实例（host 网络站点数据通常直接落在宿主机目录）；
//   - 用户可按容器 ID 手动指定（selectContainer），未命中回退默认选择。

import (
	"strings"

	servicemgrdata "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

	"github.com/moby/moby/api/types/container"
)

// matchContainers 按镜像关键字匹配服务容器，返回全部候选（含已停止）。
func matchContainers(items []container.Summary, hints []string) []*container.Summary {
	var out []*container.Summary
	for i := range items {
		c := &items[i]
		if imageMatches(c.Image, hints) {
			out = append(out, c)
		}
	}
	return out
}

// isHostNetwork 容器是否 host 网络模式。
func isHostNetwork(c *container.Summary) bool {
	return strings.EqualFold(string(c.HostConfig.NetworkMode), `host`)
}

// defaultContainer 默认选中候选容器：
// host 网络运行中 > host 网络（任意状态）> 运行中 > 首个候选；无候选返回 nil。
func defaultContainer(cands []*container.Summary) *container.Summary {
	var host, running *container.Summary
	for _, c := range cands {
		if isHostNetwork(c) && strings.EqualFold(string(c.State), `running`) {
			return c
		}
		if isHostNetwork(c) && host == nil {
			host = c
		}
		if strings.EqualFold(string(c.State), `running`) && running == nil {
			running = c
		}
	}
	switch {
	case host != nil:
		return host
	case running != nil:
		return running
	case len(cands) > 0:
		return cands[0]
	}
	return nil
}

// selectContainer 按容器 ID 精确选中候选；ID 未命中或为空时回退默认选择。
func selectContainer(cands []*container.Summary, preferredID string) *container.Summary {
	if strings.Compare(preferredID, ``) != 0 {
		for _, c := range cands {
			if strings.Compare(c.ID, preferredID) == 0 {
				return c
			}
		}
	}
	return defaultContainer(cands)
}

// orderedCandidates 把默认选中实例排在首位，其余保持原序（多实例枚举展示用）。
func orderedCandidates(cands []*container.Summary) []*container.Summary {
	def := defaultContainer(cands)
	if def == nil {
		return cands
	}
	out := make([]*container.Summary, 0, len(cands))
	out = append(out, def)
	for _, c := range cands {
		if c != def {
			out = append(out, c)
		}
	}
	return out
}

// candidateList 组装容器候选列表（供前端多实例选择，始终非 nil）。
func candidateList(cands []*container.Summary) []servicemgrdata.ContainerCandidate {
	out := make([]servicemgrdata.ContainerCandidate, 0, len(cands))
	for _, c := range cands {
		out = append(out, servicemgrdata.ContainerCandidate{
			ID:          c.ID,
			Name:        containerNameOf(c),
			Image:       c.Image,
			State:       string(c.State),
			Status:      c.Status,
			HostNetwork: isHostNetwork(c),
		})
	}
	return out
}

// imageMatches 镜像名（小写）是否包含任一识别关键字（空白关键字跳过）。
func imageMatches(image string, hints []string) bool {
	image = strings.ToLower(image)
	for _, hint := range hints {
		hint = strings.ToLower(strings.TrimSpace(hint))
		if strings.Compare(hint, ``) == 0 {
			continue
		}
		if strings.Contains(image, hint) {
			return true
		}
	}
	return false
}
