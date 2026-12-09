// daemon_status_items_list.go 列表 / 文本型配置项的比对与比较工具。
//
// 从 daemon_status_items_text.go 拆出（单文件 ≤ 300 行门禁）：镜像加速是唯一
// 按集合（忽略顺序）比对的项，而 sameStringSet / samePath / boolText 这几个
// 小工具被多处复用 —— 放在一起比散在比对函数之间更容易看全。
//
// 镜像加速的归一化（去尾斜杠 / 去重）与合法性校验在 daemon_config_mirror.go：
// 比对、落盘、拦截共用同一套规则，改口径只需改一处。
package container

import (
	"fmt"
	"strings"
)

// registryMirrorsItem 镜像加速比对。
//
// 集合比对而非顺序比对：镜像加速的先后只影响探测顺序，不构成「没生效」。
// 比对前两侧都做归一化（去尾斜杠），`https://x` 与 `https://x/` 视为同一个源
// —— 否则只是写法不同就会被误报成「待重启」。
func registryMirrorsItem(cfg *DaemonConfig, facts daemonRuntimeFacts) ItemStatus {
	it := ItemStatus{Key: `registry-mirrors`, Label: labelRegistryMirrors}
	runtime := mirrorListText(facts.registryMirror)
	if strings.Compare(runtime, ``) == 0 {
		runtime = mirrorDefaultShort
	}
	it.Runtime = runtime
	if len(cfg.RegistryMirrors) == 0 {
		it.Configured = `（未配置）`
		it.Status = StatusActive
		it.Note = `daemon.json 未配置镜像加速，拉取镜像直连 ` + mirrorDefault
		return it
	}
	it.Configured = mirrorListText(cfg.RegistryMirrors)
	if sameMirrorSet(cfg.RegistryMirrors, facts.registryMirror) {
		it.Status = StatusActive
		it.Note = `配置文件与运行时一致（忽略结尾斜杠与顺序）`
		return it
	}
	it.Status = StatusPendingRestart
	it.Note = fmt.Sprintf(`配置文件写的是 %s，实际生效值 %s，重启 Docker 后生效`,
		it.Configured, runtime)
	return it
}

// sameStringSet 忽略顺序与重复地比较两组字符串
func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := map[string]int{}
	for _, item := range a {
		counts[item]++
	}
	for _, item := range b {
		counts[item]--
		if counts[item] < 0 {
			return false
		}
	}
	return true
}

// samePath 路径比对（忽略结尾斜杠，/data/docker 与 /data/docker/ 视为同一处）
func samePath(a, b string) bool {
	trim := func(s string) string { return strings.TrimRight(strings.TrimSpace(s), `/`) }
	return strings.Compare(trim(a), trim(b)) == 0 && strings.Compare(trim(a), ``) != 0
}

// boolText 布尔值转展示文本（便于前端直接呈现「开 / 关」）
func boolText(v bool) string {
	if v {
		return `开`
	}
	return `关`
}
