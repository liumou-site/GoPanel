// loadbalance.go 上游负载均衡策略枚举。
//
// 负载均衡属于上游组（负载均衡组）的职责：后端节点在上游内以权重/备用
// 绑定，策略也在上游上配置；网站只引用上游组，不再各自配置策略。
package enum

import "strings"

// LoadBalance 负载均衡策略。
type LoadBalance string

// 负载均衡策略取值
const (
	// LoadBalanceRoundRobin 轮询（默认，不输出额外指令）
	LoadBalanceRoundRobin LoadBalance = `round_robin`
	// LoadBalanceIPHash 按客户端 IP 哈希保持会话
	LoadBalanceIPHash LoadBalance = `ip_hash`
	// LoadBalanceLeastConn 最少连接数优先
	LoadBalanceLeastConn LoadBalance = `least_conn`
	// LoadBalanceRandom 随机挑选（Caddy 支持；nginx 系按轮询渲染）
	LoadBalanceRandom LoadBalance = `random`
)

// Valid 是否为受支持的负载均衡策略。
func (l LoadBalance) Valid() bool {
	switch l {
	case LoadBalanceRoundRobin, LoadBalanceIPHash, LoadBalanceLeastConn, LoadBalanceRandom:
		return true
	default:
		return false
	}
}

// Normalize 归一化空值与非法值：空返回轮询，非法值原样返回供校验拦截。
func (l LoadBalance) Normalize() LoadBalance {
	value := LoadBalance(strings.ToLower(strings.TrimSpace(string(l))))
	if len(value) == 0 {
		return LoadBalanceRoundRobin
	}
	return value
}
