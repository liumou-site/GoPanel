// Package container 容器管理服务（Docker Engine API 封装）。
//
// 通过 Docker Engine API 操作本机 Docker（默认 /var/run/docker.sock，
// 可由 DOCKER_HOST 环境变量覆盖）。现有能力：系统信息、容器/镜像/网络/卷查询、
// 容器生命周期操作、容器日志读取、「容器配置导出为 compose YAML」，
// 以及镜像 / 网络 / 卷的未使用资源清理。
package container

import (
	"context"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// 各类 Docker 操作的默认超时（秒）。
// 列出/查询类操作 30s，写操作 60s，导出全量容器可能较多，单独放宽。
const (
	queryTimeout  = 30 * time.Second
	actionTimeout = 60 * time.Second
	exportTimeout = 120 * time.Second
	// spaceTimeout 磁盘用量扫描（`docker system df`）：它要遍历数据根统计层大小，
	// 比普通查询慢得多，清理前后各扫一次（ISSUE #140 的实际释放统计）故单独放宽。
	spaceTimeout = 120 * time.Second
)

// Service 容器管理服务。概览缓存随实例持有，Svc 为进程内共享单例。
type Service struct {
	info         infoCache
	refreshOnce  sync.Once
	statusMu     sync.Mutex
	statusCache  *DaemonStatus
	statusAt     time.Time
	buildCacheMu sync.Mutex // 构建缓存清理串行化，避免并发 prune 互踩
	builderMu    sync.Mutex // 构建器管理操作串行化，避免并发改写 buildx 配置
	// netSamples 保存每个容器上一轮的累计收发计数与采样时刻。
	// Docker Engine 的 one-shot stats 不带上一帧时间戳，无法像 CPU 那样
	// 由守护进程直接给出网络速率，只能由面板在两次轮询之间差分。
	netMu      sync.Mutex
	netSamples map[string]containerNetSample
}

// Svc 共享实例（容器域接口统一从该实例取能力）。
var Svc = &Service{}

// Client 建立容器引擎客户端：端点由 runtime_client.go 统一解析
// （DOCKER_HOST > KV 设置 > config.toml 默认值 > 内置 Docker 默认值），
// 因此容器/镜像/网络/卷与数据库容器内执行都落到同一个引擎。
//
// 工厂内保留 API 版本协商：客户端 SDK 的默认 API 版本跟随 moby/moby/api
// 模块，而宿主机上可能装着老引擎（如 UOS 打包的 18.09，上限 1.39）。
// 不协商的话 daemon 会直接拒绝：client version is too new。Kiri 同样声明
// 1.24 起的最低版本，自动协商后新引擎老引擎都兼容。
func (s *Service) Client() (*client.Client, error) {
	cli, endpoint, err := NewRuntimeClient()
	if err != nil {
		logger.Error(`连接容器引擎失败`, zap.String(`endpoint`, endpoint), zap.Error(err))
		return nil, err
	}
	return cli, nil
}

// withTimeout 返回带超时的 context 与取消函数。
func withTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
