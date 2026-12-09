// metrics_ticket.go 宿主机实时指标 WebSocket 推流：票据签发、核销与推流参数。
//
// 与容器终端 / 日志流同构：先经登录态接口签发一次性短时效票据，WS 凭票据连接
// （浏览器 WebSocket 无法携带 Authorization 头）。连接建立后的推帧与收尾见
// metrics_stream.go。
//
// 只推实时指标（Metrics），环境信息进程内基本不变，仍由 REST 拉取一次即可；
// 运行时长类字段（开机时长 / 面板运行时长）由前端基于时间基数本地走秒，
// 不占用推送带宽——这正是轮询方案的痛点：刷新节奏与真实时间脱节，秒级字段
// 只能一跳一跳地变。
package sysinfo

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// 票据错误哨兵（handler 据此区分 403 与其它错误）。
var (
	// ErrMetricsTicketInvalid 票据无效或已被使用
	ErrMetricsTicketInvalid = errors.New(`连接票据无效或已被使用`)
	// ErrMetricsTicketExpired 票据已过期
	ErrMetricsTicketExpired = errors.New(`连接票据已过期，请重新发起连接`)
)

// WS 推流参数。
const (
	// metricsTicketTTL 票据有效期（签发到建立 WS 的窗口期）
	metricsTicketTTL = 60 * time.Second
	// metricsTicketBytes 随机票据字节数（hex 编码后 64 字符）
	metricsTicketBytes = 32
	// metricsWriteWait 单次写超时
	metricsWriteWait = 10 * time.Second
	// metricsPongWait 读超时（收到 pong 续期）
	metricsPongWait = 60 * time.Second
	// metricsPingPeriod ping 周期（须小于 pongWait）
	metricsPingPeriod = 54 * time.Second
	// metricsMaxMessage 入站消息上限（客户端仅下发可选的间隔配置）
	metricsMaxMessage = 4 * 1024

	// DefaultPushInterval 默认推送间隔
	DefaultPushInterval = time.Second
	// minPushInterval 最小推送间隔（避免客户端把服务端压成忙轮询）
	minPushInterval = 500 * time.Millisecond
	// maxPushInterval 最大推送间隔
	maxPushInterval = 30 * time.Second

	// metricsEventData 指标帧事件
	metricsEventData = `metrics`
	// metricsEventError 错误帧事件（配置非法等，连接保持）
	metricsEventError = `error`
)

// metricsTicket 票据内容。
type metricsTicket struct {
	Expires time.Time // 过期时刻
}

var (
	metricsTicketMu       sync.Mutex
	metricsTickets        = map[string]metricsTicket{}
	metricsTicketUpgrader = websocket.Upgrader{
		ReadBufferSize:  2048,
		WriteBufferSize: 8192,
		CheckOrigin:     func(*http.Request) bool { return true }, //nolint:gosec // #nosec G114 -- 票据一次性且 60s 过期
	}
)

// IssueMetricsTicket 签发一次性实时指标票据，返回票据与过期时间（Unix 秒）。
func IssueMetricsTicket() (string, int64, error) {
	buf := make([]byte, metricsTicketBytes)
	if _, err := rand.Read(buf); err != nil {
		return ``, 0, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(metricsTicketTTL)
	metricsTicketMu.Lock()
	metricsTickets[token] = metricsTicket{Expires: expires}
	// 顺带清理过期票据，避免长期运行下的内存增长
	now := time.Now()
	for k, v := range metricsTickets {
		if now.After(v.Expires) {
			delete(metricsTickets, k)
		}
	}
	metricsTicketMu.Unlock()
	return token, expires.Unix(), nil
}

// consumeMetricsTicket 核销票据（单次有效）。
func consumeMetricsTicket(token string) error {
	token = strings.TrimSpace(token)
	if strings.Compare(token, ``) == 0 {
		return ErrMetricsTicketInvalid
	}
	metricsTicketMu.Lock()
	t, ok := metricsTickets[token]
	if ok {
		delete(metricsTickets, token)
	}
	metricsTicketMu.Unlock()
	if !ok {
		return ErrMetricsTicketInvalid
	}
	if time.Now().After(t.Expires) {
		return ErrMetricsTicketExpired
	}
	return nil
}
