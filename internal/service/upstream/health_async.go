// health_async.go 后端节点创建后的即时异步探活：节点新建（手动新增 /
// 商店安装自动创建 / 站点创建 / 配置导入）不再等待 60s 后台巡检，
// 创建成功立即在后台 goroutine 探测一次并落库，结果输出结构化
// 链路日志（来源、节点、在线状态、延迟、失败原因），便于按来源
// 追溯「为什么刚建的节点就是离线」。探测与落库逻辑复用 health.go
// 的 CheckNode（TCP 拨测，超时截断 [1s, 5s]），不阻塞调用方。
package upstream

import (
	logger "cnb.cool/liumou_site/Panel/GoPanel/internal/log"

	"go.uber.org/zap"
)

// CheckNodeAsync 节点创建后立即异步探活（goroutine 内 recover 防止
// 探测异常影响进程）；结果由 CheckNode 落库到节点 Online/LastCheckAt，
// 并按结论输出链路日志：在线 info、离线 warn、跳过 info（附原因）。
// source 为创建来源描述（如「手动新增」「应用 ident」），仅用于日志关联。
func (s *Service) CheckNodeAsync(nodeUuid, source string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Error(`后端节点创建后探活异常`,
					zap.String(`source`, source), zap.String(`node_uuid`, nodeUuid), zap.Any(`panic`, r))
			}
		}()
		result, err := s.CheckNode(nodeUuid)
		if err != nil {
			logger.Warn(`后端节点创建后探活失败`,
				zap.String(`source`, source), zap.String(`node_uuid`, nodeUuid), zap.Error(err))
			return
		}
		base := []zap.Field{
			zap.String(`source`, source), zap.String(`node_uuid`, result.NodeUuid),
			zap.String(`name`, result.Name), zap.String(`dial`, result.Dial),
		}
		switch result.Online {
		case `on`:
			logger.Info(`后端节点创建后探活：在线`,
				append(base, zap.Int(`latency_ms`, result.Latency))...)
		case `off`:
			logger.Warn(`后端节点创建后探活：离线`,
				append(base, zap.String(`error`, result.Error))...)
		default:
			logger.Info(`后端节点创建后探活跳过`,
				append(base, zap.String(`reason`, result.Error))...)
		}
	}()
}
