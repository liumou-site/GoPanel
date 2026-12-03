// registry_validate.go 镜像仓库入参归一化与地址校验。
package container

import (
	"fmt"
	"net"
	"strings"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
)

// validateRegistryInput 校验入参并原地归一化（地址剥离协议、名称去空白）。
func validateRegistryInput(in *RegistryInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == `` || len(in.Name) > 100 {
		return fmt.Errorf(`%w: 名称不能为空且不超过 100 字符`, ErrRegistryInvalidInput)
	}
	return normalizeRegistryEndpoint(in)
}

// normalizeRegistryEndpoint 归一化并校验仓库地址 / 协议 / 认证字段；
// 连接测试在未填写名称时也可复用。
func normalizeRegistryEndpoint(in *RegistryInput) error {
	url, scheme := normalizeRegistryURL(in.URL)
	if url == `` {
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
	case in.Protocol == ``:
		if scheme == registrydata.ProtocolHTTP {
			in.Protocol = registrydata.ProtocolHTTP
		} else {
			in.Protocol = registrydata.ProtocolHTTPS
		}
	case !registrydata.ValidProtocol(in.Protocol):
		return fmt.Errorf(`%w: 协议仅支持 https / http`, ErrRegistryInvalidInput)
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Auth && in.Username == `` {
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
		if rest := url[end+1:]; rest != `` && !strings.HasPrefix(rest, `:`) {
			return fmt.Errorf(`%w: 仓库地址 %q 不是合法的 host[:port]`, ErrRegistryInvalidInput, url)
		}
	} else if n := strings.Count(url, `:`); n > 1 {
		return fmt.Errorf(`%w: 仓库地址 %q 为裸 IPv6，请改用 [IPv6]:port 形态`, ErrRegistryInvalidInput, url)
	} else if n == 1 {
		host, _, _ = net.SplitHostPort(url)
	}
	if host == `` {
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
