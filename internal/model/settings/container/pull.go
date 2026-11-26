// pull.go 镜像拉取策略设置：持久化于 KV（system.docker_pull_strategy）。
//
// 只影响「面板发起且跟随系统设置」的拉取：
//
//	parallel（默认）多站并行竞速，先完成的站点胜出；
//	serial         按站点顺序逐个尝试，失败再换下一个（兜底）。
package container

// PullStrategySettings 镜像拉取策略。
type PullStrategySettings struct {
	// Strategy 拉取策略：parallel（并行竞速，默认）/ serial（串行兜底）
	Strategy  string `json:"strategy"`
	UpdatedAt int64  `json:"updated_at"`
}

// SavePullStrategyRequest 保存拉取策略的请求体。
type SavePullStrategyRequest struct {
	Strategy string `json:"strategy"`
}
