// compose_ports.go 编排项目宿主机映射端口解析：为非商店编排提供访问跳转链接。
//
// 商店应用的端口访问地址由应用模板 [[ports]] 声明；纯手写编排没有这份声明，
// 后端在列出 / 打开项目时直接解析 compose YAML（含同目录 .env 插值）里
// 「映射到宿主机」的端口，并**实际探测**端口协议（先 TLS 握手、再 HTTP 请求），
// 前端按探测结果拼成 http:// 或 https://主机:端口 跳转。
//
// 口径（与需求对齐）：
//   - 只认**映射到宿主机**的端口（`HOST:CONTAINER`），只写容器内端口（随机宿主端口）不展示；
//   - UDP 不展示（非 Web 端口）；
//   - 不按容器端口号猜测协议（443 ≠ https），而是在宿主机上真实发起一次请求：
//     TLS 握手成功判 https，能收到 HTTP 响应判 http，两者都不通则不展示。
package container

import (
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// probeTimeout 单个端口协议探测的总超时（TLS 握手 + HTTP 请求各占一半预算）。
const probeTimeout = 800 * time.Millisecond

// ComposePortLink 单个可跳转的宿主机映射端口。
type ComposePortLink struct {
	Service    string `json:"service"`     // compose 服务名
	HostPort   int    `json:"host_port"`   // 宿主机端口（跳转用）
	TargetPort int    `json:"target_port"` // 容器内端口（判定协议用）
	Type       string `json:"type"`        // http / https
}

// composePortDoc 只取解析端口需要的结构（ports 同时存在短字符串与长映射两种写法）。
type composePortDoc struct {
	Services map[string]struct {
		Ports []interface{} `yaml:"ports"`
	} `yaml:"services"`
}

// ComposeAccessPorts 解析指定项目 compose 文件里的宿主机映射端口访问链接。
func (s *Service) ComposeAccessPorts(project string) ([]ComposePortLink, error) {
	return s.ComposeAccessPortsAt(project, ``)
}

// ComposeAccessPortsAt 解析指定引擎上编排项目的宿主机映射端口访问链接。
func (s *Service) ComposeAccessPortsAt(project, endpoint string) ([]ComposePortLink, error) {
	configPath, err := s.composeConfigPathAt(project, endpoint)
	if err != nil {
		return nil, err
	}
	if strings.Compare(configPath, ``) == 0 {
		return []ComposePortLink{}, nil
	}
	data, err := os.ReadFile(configPath) // #nosec G304 -- 路径由容器 label / 约定目录派生
	if err != nil {
		return nil, err
	}
	env, _ := loadEnvFile(filepath.Join(filepath.Dir(configPath), `.env`))
	links := parseComposePorts(string(data), env)
	return probeComposePorts(links, `127.0.0.1`), nil
}

// parseComposePorts 纯函数：插值 .env 后解析全部宿主机映射端口（便于单测）。
func parseComposePorts(content string, env map[string]string) []ComposePortLink {
	rendered, _ := interpolateComposeVars(content, env)
	var doc composePortDoc
	if err := yaml.Unmarshal([]byte(rendered), &doc); err != nil {
		return nil
	}
	out := make([]ComposePortLink, 0, 8)
	for svc, raw := range doc.Services {
		for _, p := range raw.Ports {
			link, ok := composePortEntry(svc, p)
			if !ok {
				continue
			}
			out = append(out, link)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].HostPort < out[j].HostPort })
	return out
}

// composePortEntry 解析单个 ports 条目；不可跳转（随机宿主端口 / UDP / 区间端口）时 ok=false。
func composePortEntry(service string, p interface{}) (ComposePortLink, bool) {
	switch v := p.(type) {
	case string:
		return composePortShort(service, v)
	case map[string]interface{}:
		return composePortLongEntry(service, v)
	}
	return ComposePortLink{}, false
}

// composePortShort 短语法：`8080` / `8080:80` / `127.0.0.1:8080:80[/tcp]`。
func composePortShort(service, entry string) (ComposePortLink, bool) {
	entry = strings.TrimSpace(entry)
	proto := `tcp`
	if i := strings.Index(entry, `/`); i >= 0 {
		proto = strings.ToLower(strings.TrimSpace(entry[i+1:]))
		entry = entry[:i]
	}
	if strings.Compare(proto, `tcp`) != 0 {
		return ComposePortLink{}, false
	}
	parts := strings.Split(entry, `:`)
	var hostPart, targetPart string
	switch len(parts) {
	case 1: // 只写容器端口：宿主端口随机分配，不可跳转
		return ComposePortLink{}, false
	case 2:
		hostPart, targetPart = parts[0], parts[1]
	case 3: // host_ip:host:target
		hostPart, targetPart = parts[1], parts[2]
	default:
		return ComposePortLink{}, false
	}
	return composePortFrom(service, hostPart, targetPart)
}

// composePortLongEntry 长语法映射：{target: 80, published: 8080, protocol: tcp}。
func composePortLongEntry(service string, m map[string]interface{}) (ComposePortLink, bool) {
	if proto, _ := m[`protocol`].(string); strings.Compare(proto, ``) != 0 && !strings.HasPrefix(strings.ToLower(proto), `tcp`) {
		return ComposePortLink{}, false // udp / sctp 等非 Web 协议
	}
	target := toPortNumber(m[`target`])
	host := toPortNumber(m[`published`])
	if host <= 0 {
		return ComposePortLink{}, false // 未固定宿主机端口（随机 / 区间）
	}
	if target <= 0 {
		target = host
	}
	return composePortFrom(service, strconv.Itoa(host), strconv.Itoa(target))
}

// composePortFrom 校验宿主 / 容器端口。协议类型由实际探测决定，这里统一先记 http 占位。
func composePortFrom(service, hostPart, targetPart string) (ComposePortLink, bool) {
	host, ok := parsePortToken(hostPart)
	if !ok || host <= 0 {
		return ComposePortLink{}, false
	}
	target, _ := parsePortToken(targetPart)
	if target <= 0 {
		target = host
	}
	return ComposePortLink{Service: service, HostPort: host, TargetPort: target, Type: `http`}, true
}

// parsePortToken 解析单个端口 token；区间（3000-3005）按不可跳转处理。
func parsePortToken(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if strings.Compare(s, ``) == 0 || strings.Contains(s, `-`) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return 0, false
	}
	return n, true
}

// toPortNumber yaml 解码后可能是 int / string，统一转端口号。
func toPortNumber(v interface{}) int {
	switch raw := v.(type) {
	case int:
		return raw
	case int64:
		return int(raw)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

// probeComposePorts 并发探测每个宿主机端口的真实协议：
// TLS 握手成功记 https；否则发一个 HEAD 请求，能收到 HTTP 响应记 http；都不通则丢弃。
// host 固定传容器运行所在宿主机（后端与 docker daemon 同机，用 127.0.0.1 探测）。
func probeComposePorts(links []ComposePortLink, host string) []ComposePortLink {
	if len(links) == 0 {
		return links
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8) // 限制并发探测数
	out := make([]ComposePortLink, 0, len(links))
	var mu sync.Mutex
	for _, l := range links {
		wg.Add(1)
		go func(l ComposePortLink) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if scheme := probePortScheme(host, l.HostPort); strings.Compare(scheme, ``) != 0 {
				l.Type = scheme
				mu.Lock()
				out = append(out, l)
				mu.Unlock()
			}
		}(l)
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].HostPort < out[j].HostPort })
	return out
}

// probePortScheme 探测单个端口协议：先试 TLS 握手，再试纯 HTTP HEAD。
// 任一环节成功即返回 http / https；连接拒绝 / 超时 / 非 HTTP 响应返回空串。
func probePortScheme(host string, port int) string {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	// 1) TLS：能完成握手即判定 https（自签证书不影响判定，跳过校验；
	//    此处仅做握手探测、不发送/接收任何业务数据，无需校验证书链）
	if conn, err := net.DialTimeout(`tcp`, addr, probeTimeout); err == nil {
		// #nosec G402 -- 仅用于在宿主机本地探测端口是否提供 TLS，不校验对端证书
		tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
		_ = tlsConn.SetDeadline(time.Now().Add(probeTimeout))
		err := tlsConn.Handshake()
		_ = tlsConn.Close()
		if err == nil {
			return `https`
		}
	}
	// 2) 明文 HTTP：能收到任何字节响应即判定 http（很多服务对 HEAD 也回 4xx/5xx）
	conn, err := net.DialTimeout(`tcp`, addr, probeTimeout)
	if err != nil {
		return ``
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(probeTimeout))
	if _, err := conn.Write([]byte("HEAD / HTTP/1.0\r\n\r\n")); err != nil {
		return ``
	}
	buf := make([]byte, 16)
	if _, err := conn.Read(buf); err != nil {
		return ``
	}
	return `http`
}
