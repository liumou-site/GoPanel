// Package docker 容器管理服务（Docker Engine API 封装）。
//
// 通过 Docker Engine API 操作本机 Docker（默认 /var/run/docker.sock，
// 可由 DOCKER_HOST 环境变量覆盖）。现有能力：系统信息、容器/镜像/网络/卷查询、
// 容器生命周期操作、容器日志读取、「容器配置导出为 compose YAML」，
// 以及镜像 / 网络 / 卷的未使用资源清理。
package docker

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

// Service Docker 管理服务。概览缓存随实例持有，Svc 为进程内共享单例。
type Service struct {
	info        infoCache
	refreshOnce sync.Once
	statusMu    sync.Mutex
	statusCache *DaemonStatus
	statusAt    time.Time
}

// Svc 共享实例（容器域接口统一从该实例取能力）。
var Svc = &Service{}

// Client 建立 Docker 客户端：默认走 /var/run/docker.sock，
// 环境变量 DOCKER_HOST / DOCKER_TLS_VERIFY / DOCKER_CERT_PATH 可覆盖。
//
// 必须开启 API 版本协商：客户端 SDK 的默认 API 版本跟随 moby/moby/api
// 模块（当前 1.57），而宿主机上可能装着老引擎（如 UOS 打包的 18.09，
// 上限 1.39）。不协商的话 daemon 会直接拒绝：client version is too new，
// 症状是整个 Docker 模块报「连接失败」，实际上连通性和权限都没问题。
// 协商后客户端会在首次请求前探测 daemon 能力，把请求固定在双方都认的
// 最低版本上，新引擎老引擎都兼容。
func (s *Service) Client() (*client.Client, error) {
	cli, err := client.New(client.WithHostFromEnv(), client.WithTLSClientConfigFromEnv(),
		client.WithAPIVersionNegotiation())
	if err != nil {
		logger.Error(`连接 Docker 引擎失败`, zap.Error(err))
		return nil, err
	}
	return cli, nil
}

// withTimeout 返回带超时的 context 与取消函数。
func withTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
