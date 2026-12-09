// registry_validate.go 镜像仓库入参归一化与地址校验。
package container

import (
	"fmt"
	"net"
	"strings"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// registryMaxEngines 单个仓库最多绑定的引擎数（防止表单误提交撑爆列表）。
const registryMaxEngines = 16

// validateRegistryInput 校验入参并原地归一化（地址剥离协议、名称去空白）。
func validateRegistryInput(in *RegistryInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if strings.Compare(in.Name, ``) == 0 || len(in.Name) > 100 {
		return fmt.Errorf(`%w: 名称不能为空且不超过 100 字符`, ErrRegistryInvalidInput)
	}
	engines, err := normalizeRegistryEngines(in.Engines)
	if err != nil {
		return err
	}
	in.Engines = engines
	return normalizeRegistryEndpoint(in)
}

// normalizeRegistryEngines 归一化绑定的引擎端点：去空白、校验地址、去重、
// 拒绝 LXC（不是 Docker 兼容引擎）。不校验在线状态，暂时离线的引擎也允许
// 绑定，检测时再分别报告。
func normalizeRegistryEngines(items []string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		item, err := containersettings.ValidateRuntimeEndpoint(raw)
		if err != nil || strings.Compare(item, ``) == 0 {
			return nil, fmt.Errorf(`%w: 绑定引擎地址不合法: %s`, ErrRegistryInvalidInput, strings.TrimSpace(raw))
		}
		kind := containersettings.DetectRuntimeKind(item)
		if !IsDockerCompatibleKind(kind) {
			return nil, fmt.Errorf(`%w: 引擎 %s 不是 Docker 兼容引擎`, ErrRegistryInvalidInput, item)
		}
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
		if len(out) > registryMaxEngines {
			return nil, fmt.Errorf(`%w: 单个仓库最多绑定 %d 个引擎`, ErrRegistryInvalidInput, registryMaxEngines)
		}
	}
	return out, nil
}

// normalizeRegistryEndpoint 归一化并校验仓库地址 / 协议 / 认证字段；
// 连接测试在未填写名称时也可复用。
func normalizeRegistryEndpoint(in *RegistryInput) error {
	url, scheme := normalizeRegistryURL(in.URL)
	if strings.Compare(url, ``) == 0 {
		return fmt.Errorf(`%w: 仓库地址不能为空`, ErrRegistryInvalidInput)
	}
	if strings.ContainsAny(url, ` @#?&=`) || strings.Contains(url, `/`) {
		return fmt.Errorf(`%w: 仓库地址只填 host[:port]，不含路径与账号等额外信息`, ErrRegistryInvalidInput)
	}
	if err := validRegistryHost(url); err != nil {
		return err
	}
	in.URL = url
	switch {
	case strings.Compare(in.Protocol, ``) == 0:
		if strings.Compare(scheme, registrydata.ProtocolHTTP) == 0 {
			in.Protocol = registrydata.ProtocolHTTP
		} else {
			in.Protocol = registrydata.ProtocolHTTPS
		}
	case !registrydata.ValidProtocol(in.Protocol):
		return fmt.Errorf(`%w: 协议仅支持 https / http`, ErrRegistryInvalidInput)
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Auth && strings.Compare(in.Username, ``) == 0 {
		return fmt.Errorf(`%w: 启用认证时用户名不能为空`, ErrRegistryInvalidInput)
	}
	if !in.Auth {
		in.Username = ``
		in.Password = ``
	}
	return nil
}

// normalizeRegistryURL 归一化仓库地址：去协议前缀与尾部斜杠、转小写；
// 返回归一化地址与从地址推断的协议（无前缀时为空串）。
func normalizeRegistryURL(input string) (string, string) {
	s := strings.TrimSpace(input)
	scheme := ``
	if i := strings.Index(s, `://`); i > 0 {
		scheme = strings.ToLower(s[:i])
		s = s[i+3:]
	}
	return strings.ToLower(strings.TrimSuffix(s, `/`)), scheme
}

// validRegistryHost 校验 host[:port] 形态的仓库地址（域名 / IPv4 / [IPv6]:port）。
func validRegistryHost(url string) error {
	host := url
	if strings.HasPrefix(url, `[`) {
		end := strings.Index(url, `]`)
		if end < 0 {
			return fmt.Errorf(`%w: 仓库地址 %q 缺少 IPv6 收尾括号`, ErrRegistryInvalidInput, url)
		}
		host = url[1:end]
		if rest := url[end+1:]; strings.Compare(rest, ``) != 0 && !strings.HasPrefix(rest, `:`) {
			return fmt.Errorf(`%w: 仓库地址 %q 不是合法的 host[:port]`, ErrRegistryInvalidInput, url)
		}
	} else if n := strings.Count(url, `:`); n > 1 {
		return fmt.Errorf(`%w: 仓库地址 %q 为裸 IPv6，请改用 [IPv6]:port 形态`, ErrRegistryInvalidInput, url)
	} else if n == 1 {
		host, _, _ = net.SplitHostPort(url)
	}
	if strings.Compare(host, ``) == 0 {
		return fmt.Errorf(`%w: 仓库地址 %q 缺少主机名`, ErrRegistryInvalidInput, url)
	}
	if net.ParseIP(host) == nil && !validRegistryHostname(host) {
		return fmt.Errorf(`%w: 仓库地址 %q 不是合法的 host[:port]`, ErrRegistryInvalidInput, url)
	}
	return nil
}

// validRegistryHostname 校验域名形态（字母数字与 . -，最长 255）。
func validRegistryHostname(host string) bool {
	if len(host) > 255 {
		return false
	}
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-':
		default:
			return false
		}
	}
	return true
}
