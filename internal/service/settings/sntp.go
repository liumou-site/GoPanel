// sntp.go 极简 SNTP 客户端（RFC 4330）。
//
// 向 NTP 服务器发一次 UDP 查询并解析响应，返回服务器时间与本机时钟偏移，
// 供手动同步使用。不依赖本机安装任何 NTP 客户端（chrony / ntpdate 缺失
// 也能同步）。
package settings

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// ntpEpochOffset NTP 纪元（1900-01-01）与 Unix 纪元的差值（秒）
const ntpEpochOffset = 2208988800

// sntpResult 单次查询结果。
type sntpResult struct {
	Server string        // 实际响应的服务器（host:port）
	Offset time.Duration // 本机时钟相对服务器的偏移（正 = 本机慢）
	RTT    time.Duration // 往返耗时
	// ServerAt 服务器时钟刻度上的当前时刻（t3，服务器 Transmit Timestamp）
	ServerAt time.Time
}

// sntpQuery 向 server（host 或 host:port，默认 UDP 123）发起一次 SNTP 查询。
func sntpQuery(server string, timeout time.Duration) (*sntpResult, error) {
	host, port, err := splitNTPHost(server)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout(`udp`, addr, timeout)
	if err != nil {
		return nil, fmt.Errorf(`连接 %s 失败：%v`, addr, err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	// 48 字节请求：LI=0 / VN=4 / Mode=3(client)，Transmit 带上客户端发送时刻
	packet := make([]byte, 48)
	packet[0] = 0x1b
	t1 := time.Now()
	binary.BigEndian.PutUint32(packet[40:44], ntpSeconds(t1))
	binary.BigEndian.PutUint32(packet[44:48], ntpFraction(t1))
	if _, err = conn.Write(packet); err != nil {
		return nil, fmt.Errorf(`发送请求失败：%v`, err)
	}
	resp := make([]byte, 48)
	if _, err = conn.Read(resp); err != nil {
		return nil, fmt.Errorf(`读取响应失败（%s）：%v`, addr, err)
	}
	t4 := time.Now()
	if len(resp) < 48 {
		return nil, fmt.Errorf(`%s 响应长度不足`, addr)
	}
	if mode := resp[0] & 0x07; mode != 4 && mode != 5 {
		return nil, fmt.Errorf(`%s 响应不是 NTP 服务器报文（mode=%d）`, addr, mode)
	}
	// 标准 SNTP 偏移：t1 客户端发送、t2 服务器接收（回显于 Originate）、
	// t3 服务器发送、t4 客户端接收；offset=((t2-t1)+(t3-t4))/2
	t1s := fromNTPTime(resp[24:32])
	t2 := fromNTPTime(resp[32:40])
	t3 := fromNTPTime(resp[40:48])
	_ = t1s // Originate 仅用于严格校验回显，此处信任服务器不做匹配失败处理
	offset := (t2.Sub(t1) + t3.Sub(t4)) / 2
	rtt := t4.Sub(t1) - t3.Sub(t2)
	return &sntpResult{Server: server, Offset: offset, RTT: rtt, ServerAt: t3}, nil
}

// splitNTPHost 拆分 host[:port]（缺省端口 123），返回 host 与端口字符串。
func splitNTPHost(server string) (string, string, error) {
	server = strings.TrimSpace(server)
	if strings.Compare(server, ``) == 0 {
		return ``, ``, fmt.Errorf(`NTP 服务器不能为空`)
	}
	if !strings.Contains(server, `:`) {
		if !validNTPHost(server) {
			return ``, ``, fmt.Errorf(`NTP 服务器不合法：%s`, server)
		}
		return server, `123`, nil
	}
	host, port, err := net.SplitHostPort(server)
	if err != nil || strings.Compare(host, ``) == 0 {
		return ``, ``, fmt.Errorf(`NTP 服务器地址不合法：%s`, server)
	}
	if strings.Compare(port, ``) == 0 {
		port = `123`
	}
	if n, perr := strconv.Atoi(port); perr != nil || n <= 0 || n > 65535 {
		return ``, ``, fmt.Errorf(`NTP 端口不合法：%s`, server)
	}
	if !validNTPHost(host) {
		return ``, ``, fmt.Errorf(`NTP 服务器不合法：%s`, server)
	}
	return host, port, nil
}

// validNTPHost 校验主机名或 IP 地址。
func validNTPHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	host = strings.TrimSuffix(host, `.`)
	if strings.Compare(host, ``) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, `.`) {
		if strings.Compare(label, ``) == 0 || len(label) > 63 {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				return false
			}
		}
	}
	return true
}

// ntpSeconds Unix 时间 → NTP 秒（大端 32 位）。
func ntpSeconds(t time.Time) uint32 {
	return uint32(t.Unix() + ntpEpochOffset) // #nosec G115 -- NTP 32 位秒即协议定义的回绕语义
}

// ntpFraction Unix 时间的纳秒部分 → NTP 小数部分（大端 32 位）。
func ntpFraction(t time.Time) uint32 {
	return uint32(uint64(t.Nanosecond()) * (1 << 32) / 1e9) // #nosec G115 -- 纳秒 < 1e9，乘 2^32 不超出 uint64；截断到 uint32 即协议小数部分
}

// fromNTPTime 解析 8 字节 NTP 时间戳（秒 + 小数）为 Unix 时间。
func fromNTPTime(b []byte) time.Time {
	sec := int64(binary.BigEndian.Uint32(b[0:4])) - ntpEpochOffset
	frac := binary.BigEndian.Uint32(b[4:8])
	ns := int64(frac) * 1e9 / (1 << 32)
	return time.Unix(sec, ns)
}
