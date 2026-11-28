package nodetunnel

import (
	"context"
	"errors"
	"time"

	nd "cnb.cool/liumou178/GoPanel/internal/model/nodetunnel"
)

const (
	// writeWait 单次写帧 / 写控制帧的等待上限。
	writeWait = 10 * time.Second
	// pendingCapacity 同一时刻允许的在途 REST 请求数（并发资源页 + 监控采样）。
	pendingCapacity = 64
)

// RequestBudget 隧道通道单请求的总预算（发送 + 子节点执行 + 响应回收）。
//
// 主节点网关（nodegateway）与子节点执行预算必须取同一值：主节点先到的话
// 子节点还在白跑，结果会被直接丢弃；子节点先到则能回发一个明确的超时响应。
// 取值对齐主面板 HTTP 服务器的 WriteTimeout=120s —— 那是浏览器可见响应的
// 硬上限，隧道预算对齐它之后，长耗时操作（容器导出 120s、镜像导入、文件
// 操作）在直连与隧道两条通道上行为一致，旧的 30s 会让「直连能过、纯隧道
// 环境必挂」且错误形态不同。
const RequestBudget = 120 * time.Second

// requestExecTimeout 子节点侧执行单个入站请求 / 建立一条 WS 桥的预算上限
// （WS 桥仅约束建立握手，桥建立后独立存活）。与主节点网关共享 RequestBudget。
const requestExecTimeout = RequestBudget

// errConnClosed 连接已关闭（transport 层转换为 HTTP 502 语义由调用方兜底）。
var errConnClosed = connClosedError{}

// errTooManyPending 在途请求超过上限。刻意与「连接已关闭」分开报：
// 过载和断线在日志里必须能区分，否则排障会朝完全错误的方向去查。
var errTooManyPending = errors.New(`节点隧道在途请求过多`)

type connClosedError struct{}

func (connClosedError) Error() string { return `节点隧道连接已关闭` }

// RequestHandler 子节点侧处理一个 REST 请求并返回响应（主节点侧为 nil）。
type RequestHandler func(ctx context.Context, req *nd.Req) *nd.Resp

// WSOpenHandler 子节点侧建立一条 WS 桥（主节点侧为 nil）；返回错误时向主节点
// 回发 ws_close 收敛桥。
type WSOpenHandler func(ctx context.Context, open *nd.WSOpen, sid string) error
