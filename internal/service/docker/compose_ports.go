// compose_ports.go 编排项目宿主机映射端口解析：为非商店编排提供访问跳转链接。
//
// 商店应用的端口访问地址由应用模板 [[ports]] 声明；纯手写编排没有这份声明，
// 后端在列出 / 打开项目时直接解析 compose YAML（含同目录 .env 插值）里
// 「映射到宿主机」的端口，前端按 http/https 拼成 http://主机:端口 跳转。
//
// 口径（与需求对齐）：
//   - 只认**映射到宿主机**的端口（`HOST:CONTAINER`），只写容器内端口（随机宿主端口）不展示；
//   - UDP 不展示（非 Web 端口）；
//   - 容器侧 443 或名称含 https 的映射按 https 展示，其余 TCP 映射按 http 展示。
package docker

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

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

// composePortLong ports 长语法条目（target/published/protocol 为 docker compose 原生键）。
type composePortLong struct {
	Target    int         `yaml:"target"`
	Published interface{} `yaml:"published"`
	Protocol  string      `yaml:"protocol"`
}

// ComposeAccessPorts 解析指定项目 compose 文件里的宿主机映射端口访问链接。
func (s *Service) ComposeAccessPorts(project string) ([]ComposePortLink, error) {
	configPath, err := s.composeConfigPath(project)
	if err != nil {
		return nil, err
	}
	if configPath == `` {
		return []ComposePortLink{}, nil
	}
	data, err := os.ReadFile(configPath) // #nosec G304 -- 路径由容器 label / 约定目录派生
	if err != nil {
		return nil, err
	}
	env, _ := loadEnvFile(filepath.Join(filepath.Dir(configPath), `.env`))
	return parseComposePorts(string(data), env), nil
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
	if proto != `tcp` {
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
	if proto, _ := m[`protocol`].(string); proto != `` && !strings.HasPrefix(strings.ToLower(proto), `tcp`) {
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
	link, ok := composePortFrom(service, strconv.Itoa(host), strconv.Itoa(target))
	if !ok {
		return ComposePortLink{}, false
	}
	if appProto, _ := m[`app_protocol`].(string); strings.Contains(strings.ToLower(appProto), `https`) {
		link.Type = `https`
	}
	return link, true
}

// composePortFrom 校验宿主 / 容器端口并判定协议类型。
func composePortFrom(service, hostPart, targetPart string) (ComposePortLink, bool) {
	host, ok := parsePortToken(hostPart)
	if !ok || host <= 0 {
		return ComposePortLink{}, false
	}
	target, _ := parsePortToken(targetPart)
	if target <= 0 {
		target = host
	}
	typ := `http`
	if target == 443 {
		typ = `https`
	}
	return ComposePortLink{Service: service, HostPort: host, TargetPort: target, Type: typ}, true
}

// parsePortToken 解析单个端口 token；区间（3000-3005）按不可跳转处理。
func parsePortToken(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == `` || strings.Contains(s, `-`) {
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
