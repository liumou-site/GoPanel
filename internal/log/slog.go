// slog.go slog → zap 桥接。
//
// 标准响应库（cnb.cool/liuyi178/library/response）按 Go 生态惯例使用
// log/slog 输出错误分级日志（4xx WARN / 5xx ERROR，其余 INFO）。宿主项目
// 统一走 zap（JSON 编码、双输出、轮转），这里在日志器每次安装时把 zap
// 核心注册为 slog 默认 Handler，使库内日志与应用日志共用同一输出链路，
// 不产生第二条游离的 stderr 文本日志。
package logger

import (
	"log/slog"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
)

// bridgeSlog 把 slog 默认日志器接到 zap 核心。
// activateLogger 每次重建（Init / SetOutput / Reload）后调用，
// 保证 slog 输出始终跟随最新的输出目标与级别配置。
func bridgeSlog(l *zap.Logger) {
	if l == nil {
		return
	}
	// 级别不做二次过滤，交给 zap core 的 level enabler 统一控制
	slog.SetDefault(slog.New(zapslog.NewHandler(l.Core())))
}
