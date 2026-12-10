// registry.go Docker 镜像仓库管理（列表 / 新增 / 编辑 / 删除）。
//
// 仓库条目落库（表 docker_registry，见 model/registry），登录密码经
// internal/secret 的 AES-256-GCM 密钥体系加密（上下文 ContextRegistryCredential），
// 接口一律不回传明文。地址只保存 host[:port]；协议单独记录（可从地址前缀
// 推断），http 仓库需 daemon 端 insecure-registries 放行方可拉取（见配置页
// daemon_config）。连通性检测见 registry_check.go。
package container

import (
	"errors"
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	registryrepo "cnb.cool/liumou178/GoPanel/internal/repository/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"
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
	Name     string                `json:"name"`     // 名称（唯一）
	URL      string                `json:"url"`      // 仓库地址 host[:port]；可带 http(s):// 前缀，保存时剥离
	Protocol registrydata.Protocol `json:"protocol"` // https / http；留空时由地址前缀推断，缺省 https
	Auth     bool                  `json:"auth"`     // 是否启用认证
	Username string                `json:"username"` // 用户名（auth 启用时必填）
	Password string                `json:"password"` // 密码；新增时 auth 启用必填，编辑留空表示保持不变
	Engines  []string              `json:"engines"`  // 绑定的 Docker 兼容引擎端点；空 = 仅默认引擎
}

// RegistryItem 镜像仓库列表条目（不回传密码明文）。
type RegistryItem struct {
	Id             uint                     `json:"id"`              // 主键
	Name           string                   `json:"name"`            // 名称
	URL            string                   `json:"url"`             // 仓库地址（host[:port]）
	Protocol       registrydata.Protocol    `json:"protocol"`        // https / http
	Auth           bool                     `json:"auth"`            // 是否启用认证
	Username       string                   `json:"username"`        // 用户名
	HasAuth        bool                     `json:"has_auth"`        // 是否已配置密码
	NetworkStatus  registrydata.CheckStatus `json:"network_status"`  // 网络访问状态 success / fail / unknown
	NetworkMessage string                   `json:"network_message"` // 网络访问检测说明
	AuthStatus     registrydata.CheckStatus `json:"auth_status"`     // 登录状态 success / fail / not_required / unknown
	AuthMessage    string                   `json:"auth_message"`    // 登录认证检测说明
	Created        uint                     `json:"created"`         // 创建时间（Unix 秒）
	Updated        uint                     `json:"updated"`         // 更新时间（Unix 秒）
	Engines        []string                 `json:"engines"`         // 绑定的引擎端点；空 = 仅默认引擎
}

// RegistryListResult 镜像仓库分页列表。
type RegistryListResult struct {
	List  []*RegistryItem `json:"list"`  // 当前页仓库
	Total int64           `json:"total"` // 总数
	Page  int             `json:"page"`  // 当前页
	Size  int             `json:"size"`  // 每页条数
}

// RegistryTestResult 未保存仓库配置的连接测试结果。
type RegistryTestResult struct {
	NetworkStatus  registrydata.CheckStatus `json:"network_status"`  // 网络访问状态
	NetworkMessage string                   `json:"network_message"` // 网络访问说明
	AuthStatus     registrydata.CheckStatus `json:"auth_status"`     // 登录状态；匿名仓库为 not_required
	AuthMessage    string                   `json:"auth_message"`    // 登录认证说明
}

// ListRegistries 返回全部镜像仓库（id 升序），供内部检测 / 凭据匹配使用。
func (s *Service) ListRegistries() ([]*RegistryItem, error) {
	rows, err := registryrepo.New().List(nil)
	if err != nil {
		return nil, err
	}
	bindings, err := registryEnginesForRows(rows)
	if err != nil {
		return nil, err
	}
	items := make([]*RegistryItem, 0, len(rows))
	for _, m := range rows {
		item := newRegistryItem(m)
		item.Engines = bindings[m.Id]
		items = append(items, item)
	}
	return items, nil
}

// ListRegistriesPage 分页返回镜像仓库（id 升序）；page/size 非法时使用默认值。
func (s *Service) ListRegistriesPage(page, size int) (*RegistryListResult, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	rows, p, err := registryrepo.New().ListPage(nil, page, size)
	if err != nil {
		return nil, err
	}
	bindings, err := registryEnginesForRows(rows)
	if err != nil {
		return nil, err
	}
	items := make([]*RegistryItem, 0, len(rows))
	for _, m := range rows {
		item := newRegistryItem(m)
		item.Engines = bindings[m.Id]
		items = append(items, item)
	}
	return &RegistryListResult{List: items, Total: p.Total, Page: p.Page, Size: p.Size}, nil
}

// registryEnginesForRows 批量加载一组仓库的引擎绑定，避免逐行查询数据库。
func registryEnginesForRows(rows []*registrydata.Registry) (map[uint][]string, error) {
	ids := make([]uint, 0, len(rows))
	for _, m := range rows {
		ids = append(ids, m.Id)
	}
	return registryrepo.NewEngineBind().ListByRegistryIDs(ids)
}

// CreateRegistry 新增镜像仓库（名称唯一；密码加密落库）。
func (s *Service) CreateRegistry(in *RegistryInput) (*RegistryItem, error) {
	if err := validateRegistryInput(in); err != nil {
		return nil, err
	}
	if in.Auth && strings.Compare(in.Password, ``) == 0 {
		return nil, fmt.Errorf(`%w: 启用认证时密码不能为空`, ErrRegistryInvalidInput)
	}
	repo := registryrepo.New()
	if _, err := repo.GetBy(&registrydata.QueryRequest{Name: in.Name}); err == nil {
		return nil, ErrRegistryNameExists
	} else if !errors.Is(err, berrors.ErrNotFound) {
		return nil, err
	}
	m := &registrydata.Registry{
		Name:          in.Name,
		URL:           in.URL,
		Protocol:      in.Protocol,
		Auth:          in.Auth,
		Username:      in.Username,
		NetworkStatus: registrydata.StatusUnknown,
		AuthStatus:    registrydata.StatusUnknown,
	}
	enc, err := secret.Encrypt(in.Password, secret.ContextRegistryCredential)
	if err != nil {
		return nil, err
	}
	m.Password = enc
	if err := repo.TxCreate(m, in.Engines); err != nil {
		return nil, err
	}
	item := newRegistryItem(m)
	item.Engines = in.Engines
	return item, nil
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
	case strings.Compare(in.Password, ``) != 0:
		enc, eerr := secret.Encrypt(in.Password, secret.ContextRegistryCredential)
		if eerr != nil {
			return nil, eerr
		}
		m.Password = enc
	}
	if err := repo.TxUpdate(m, in.Engines); err != nil {
		return nil, err
	}
	item := newRegistryItem(m)
	item.Engines = in.Engines
	return item, nil
}

// DeleteRegistry 删除镜像仓库；不存在时报错。
func (s *Service) DeleteRegistry(id uint) error {
	repo := registryrepo.New()
	if _, err := repo.GetBy(&registrydata.QueryRequest{Id: id}); err != nil {
		return err
	}
	return repo.TxDelete(id)
}
