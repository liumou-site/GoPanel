package port

// netspeed_parse.go —— ss -tinop 输出的解析与正则（纯函数，无副作用）。
// 与 netspeed.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 采集编排（采样、差值与缓存）见 netspeed.go。

import (
	"regexp"
	"strconv"
	"strings"
)

// usersRe 匹配 ss -p 的进程字段：users:(("sshd",pid=812,fd=4),("sshd",pid=813,fd=4))
var (
	usersRe   = regexp.MustCompile(`users:\((.*)\)`)
	pidItemRe = regexp.MustCompile(`\("([^"]+)",pid=(\d+)`)
	sentRe    = regexp.MustCompile(`bytes_sent:(\d+)`)
	recvRe    = regexp.MustCompile(`bytes_received:(\d+)`)
)

// parseSSOutput 解析 ss -tinop 输出：连接头行（含 users 进程字段）+
// 缩进的 tcp_info 续行（含 bytes_sent / bytes_received）。
func parseSSOutput(text string) []speedConn {
	out := []speedConn{}
	var current *speedConn
	for _, line := range strings.Split(text, "\n") {
		if strings.Compare(strings.TrimSpace(line), ``) == 0 {
			continue
		}
		indented := line[0] == ' ' || line[0] == '\t'
		if indented {
			if current == nil {
				continue
			}
			if m := sentRe.FindStringSubmatch(line); m != nil {
				current.sample.sent, _ = strconv.ParseUint(m[1], 10, 64)
			}
			if m := recvRe.FindStringSubmatch(line); m != nil {
				current.sample.recv, _ = strconv.ParseUint(m[1], 10, 64)
			}
			continue
		}
		// 跳过表头
		if strings.HasPrefix(line, `State `) || strings.HasPrefix(line, `Netid`) {
			current = nil
			continue
		}
		conn := parseSSHeader(line)
		if conn == nil {
			current = nil
			continue
		}
		out = append(out, *conn)
		current = &out[len(out)-1]
	}
	return out
}

// parseSSHeader 解析连接头行：取四元组标识与进程归属
func parseSSHeader(line string) *speedConn {
	fields := strings.Fields(line)
	if len(fields) < 4 {
		return nil
	}
	// 形如：ESTAB 0 0 10.0.0.5:22 10.0.0.1:50234 users:(("sshd",pid=812,fd=4)) timer:(..)
	// 定位地址对：前两个字段为状态与队列，后面连续两个含 ":" 的字段即 local peer
	idx := -1
	for i := 3; i < len(fields) && i < 6; i++ {
		if strings.Contains(fields[i], `:`) && i+1 < len(fields) && strings.Contains(fields[i+1], `:`) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	conn := &speedConn{key: fields[idx] + `-` + fields[idx+1]}
	if m := usersRe.FindStringSubmatch(line); m != nil {
		for _, item := range pidItemRe.FindAllStringSubmatch(m[1], -1) {
			conn.process = item[1]
			if pid, err := strconv.Atoi(item[2]); err == nil && pid > 0 {
				conn.pids = append(conn.pids, pid)
			}
		}
	}
	return conn
}
