// engine_endpoint_status.go 引擎端点可用性判定（设置保存与默认端点解析共用）。
//
// DetectEngines / AvailableEngines 只做候选发现；运行中的默认端点还需要额外
// 判定「是否存在、当前面板用户能否连上、是否被引擎自身限制」。把这些判断
// 收在一处，避免 config.toml 自定义端点绕过用户态 Kiri 的受限规则。
package container

import (
	"fmt"
	"net/url"
	"strings"
)

// EndpointRestriction 返回端点因引擎限制不可用于跑容器的原因（空串表示无限制）。
//
// Linux 上普通用户的 Kiri daemon 可以监听 socket、读取已有数据，但创建容器
// 会报 needs root；自定义端点（config.toml / 历史保存）也必须套同一条规则，
// 不能因为路径不在扫描目录里就当成可用引擎。
func EndpointRestriction(kind, endpoint string) string {
	clean := strings.TrimSpace(endpoint)
	// 显式纳管的用户级引擎豁免受限规则：用户在引擎管理里添加时已知
	// 「用户态 Kiri 需要 root 守护进程」并承诺自行保证其可用。
	if IsManagedUserEngine(clean) {
		return ``
	}
	parsed, err := url.Parse(clean)
	if err != nil || !strings.EqualFold(parsed.Scheme, `unix`) {
		return ``
	}
	return userEngineRestriction(strings.ToLower(strings.TrimSpace(kind)), parsed.Path)
}

// RuntimeEndpointIssue 返回默认端点当前不可用的原因（空串表示可用）。
//
// 存在性 / 可连性只对 unix socket 做本地检查；tcp 端点的真实可达性仍由
// 保存前 Probe 负责，避免解析默认端点的热路径上发起网络请求。
func RuntimeEndpointIssue(endpoint, kind string) string {
	clean := strings.TrimSpace(endpoint)
	if strings.Compare(clean, ``) == 0 {
		return `容器引擎端点为空`
	}
	if strings.Compare(strings.TrimSpace(kind), ``) == 0 {
		kind = DetectRuntimeKind(clean)
	}
	if reason := EndpointRestriction(kind, clean); strings.Compare(reason, ``) != 0 {
		return reason
	}
	if !endpointExistsFn(clean) {
		return fmt.Sprintf(`容器引擎端点不存在：%s`, clean)
	}
	if !endpointAccessible(clean) {
		return fmt.Sprintf(`当前面板用户无法连接容器引擎端点：%s`, clean)
	}
	return ``
}
