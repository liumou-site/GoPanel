// registry.go Docker 镜像仓库管理（列表 / 新增 / 编辑 / 删除）。
//
// 仓库条目落库（表 docker_registry，见 model/registry），登录密码经
// internal/secret 的 AES-256-GCM 密钥体系加密（上下文 ContextRegistryCredential），
// 接口一律不回传明文。地址只保存 host[:port]；协议单独记录（可从地址前缀
// 推断），http 仓库需 daemon 端 insecure-registries 放行方可拉取（见配置页
// daemon_config）。连通性检测见 registry_check.go。
package docker

import (
	"errors"
	"fmt"
	"net"
	"strings"

	berrors "cnb.cool/liumou_site/Panel/GoPanel/internal/errors"
	registrydata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/registry"
	registryrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/registry"
	"cnb.cool/liumou_site/Panel/GoPanel/internal/secret"
)

// 领域错误（handler 据此映射 HTTP 状态码）。
var (
	// ErrRegistryInvalidInput 仓库参数不合法
	ErrRegistryInvalidInput = errors.New(`镜像仓库参数不合法`)
	// ErrRegistryNameExists 同名仓库已存在
	ErrRegistryNameExists = errors.New(`同名镜像仓库已存在`)
)

// RegistryInput 新增 / 编辑镜像仓库的入参。
type RegistryInput struct {
	Name     string `json:"name"`     // 名称（唯一）
	URL      string `json:"url"`      // 仓库地址 host[:port]；可带 http(s):// 前缀，保存时剥离
	Protocol string `json:"protocol"` // https / http；留空时由地址前缀推断，缺省 https
	Auth     bool   `json:"auth"`     // 是否启用认证
	Username string `json:"username"` // 用户名（auth 启用时必填）
	Password string `json:"password"` // 密码；新增时 auth 启用必填，编辑留空表示保持不变
}

// RegistryItem 镜像仓库列表条目（不回传密码明文）。
type RegistryItem struct {
	Id       uint   `json:"id"`       // 主键
	Name     string `json:"name"`     // 名称
	URL      string `json:"url"`      // 仓库地址（host[:port]）
	Protocol string `json:"protocol"` // https / http
	Auth     bool   `json:"auth"`     // 是否启用认证
	Username string `json:"username"` // 用户名
	HasAuth  bool   `json:"has_auth"` // 是否已配置密码
	Status   string `json:"status"`   // 最近检测状态
	Message  string `json:"message"`  // 最近检测结果说明
	Created  uint   `json:"created"`  // 创建时间（Unix 秒）
	Updated  uint   `json:"updated"`  // 更新时间（Unix 秒）
}

// ListRegistries 返回全部镜像仓库（id 升序）。
func (s *Service) ListRegistries() ([]*RegistryItem, error) {
	rows, err := registryrepo.New().List(nil)
	if err != nil {
		return nil, err
	}
	items := make([]*RegistryItem, 0, len(rows))
	for _, m := range rows {
		items = append(items, newRegistryItem(m))
	}
	return items, nil
}

// CreateRegistry 新增镜像仓库（名称唯一；密码加密落库）。
func (s *Service) CreateRegistry(in *RegistryInput) (*RegistryItem, error) {
	if err := validateRegistryInput(in); err != nil {
		return nil, err
	}
	if in.Auth && in.Password == `` {
		return nil, fmt.Errorf(`%w: 启用认证时密码不能为空`, ErrRegistryInvalidInput)
	}
	repo := registryrepo.New()
	if _, err := repo.GetBy(&registrydata.QueryRequest{Name: in.Name}); err == nil {
		return nil, ErrRegistryNameExists
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	m := &registrydata.Registry{
		Name:     in.Name,
		URL:      in.URL,
		Protocol: in.Protocol,
		Auth:     in.Auth,
		Username: in.Username,
		Status:   registrydata.StatusUnknown,
	}
	enc, err := secret.Encrypt(in.Password, secret.ContextRegistryCredential)
	if err != nil {
		return nil, err
	}
	m.Password = enc
	if err := repo.Create(m); err != nil {
		return nil, err
	}
	return newRegistryItem(m), nil
}

// UpdateRegistry 编辑镜像仓库；Password 留空表示保持原密码不变。
func (s *Service) UpdateRegistry(id uint, in *RegistryInput) (*RegistryItem, error) {
	if err := validateRegistryInput(in); err != nil {
		return nil, err
	}
	repo := registryrepo.New()
	m, err := repo.GetBy(&registrydata.QueryRequest{Id: id})
	if err != nil {
		return nil, err
	}
	if dup, gerr := repo.GetBy(&registrydata.QueryRequest{Name: in.Name}); gerr == nil && dup.Id != id {
		return nil, ErrRegistryNameExists
	} else if gerr != nil && !errors.Is(gerr, berrors.ErrNotFound) {
		return nil, gerr
	}
	m.Name, m.URL, m.Protocol, m.Auth, m.Username = in.Name, in.URL, in.Protocol, in.Auth, in.Username
	switch {
	case !in.Auth:
		m.Password = ``
	case in.Password != ``:
		enc, eerr := secret.Encrypt(in.Password, secret.ContextRegistryCredential)
		if eerr != nil {
			return nil, eerr
		}
		m.Password = enc
	}
	if err := repo.Update(m); err != nil {
		return nil, err
	}
	return newRegistryItem(m), nil
}

// DeleteRegistry 删除镜像仓库；不存在时报错。
func (s *Service) DeleteRegistry(id uint) error {
	repo := registryrepo.New()
	if _, err := repo.GetBy(&registrydata.QueryRequest{Id: id}); err != nil {
		return err
	}
	return repo.Delete(id)
}

// newRegistryItem 落库实体转列表条目（密码不回传，仅以 HasAuth 描述）。
func newRegistryItem(m *registrydata.Registry) *RegistryItem {
	return &RegistryItem{
		Id:       m.Id,
		Name:     m.Name,
		URL:      m.URL,
		Protocol: m.Protocol,
		Auth:     m.Auth,
		Username: m.Username,
		HasAuth:  m.Password != ``,
		Status:   m.Status,
		Message:  m.Message,
		Created:  m.Created,
		Updated:  m.Updated,
	}
}

// validateRegistryInput 校验入参并原地归一化（地址剥离协议、名称去空白）。
func validateRegistryInput(in *RegistryInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == `` || len(in.Name) > 100 {
		return fmt.Errorf(`%w: 名称不能为空且不超过 100 字符`, ErrRegistryInvalidInput)
	}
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
