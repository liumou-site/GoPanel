// store_spec_export.go 应用描述的反向序列化：把规范化后的 StoreAppSpec 写回
// app.toml（离线导出的专用配置文件）。解析端是 appFileRaw（store_spec_raw.go），
// 这里的字段名与之一一对应，保证导出文件可以被 ParseStoreApp 原样解析回来。
package service

import (
	"github.com/pelletier/go-toml/v2"
)

// exportSpecFile app.toml 输出结构（与 appFileRaw 字段名一一对应）。
// 仅导出有内容的字段（omitempty），空声明不写键，保持文件整洁。
type exportSpecFile struct {
	Schema   string `toml:"schema,omitempty"`
	Ident    string `toml:"ident"`
	Name     string `toml:"name,omitempty"`
	Version  string `toml:"version"`
	Category string `toml:"category,omitempty"`
	// Type 应用类型：单类型写字符串、多类型写数组（与解析端 appFileRaw.Type any 同口径）
	Type         any                 `toml:"type"`
	Icon         string              `toml:"icon,omitempty"`
	Homepage     string              `toml:"homepage,omitempty"`
	Repository   string              `toml:"repository,omitempty"`
	OpenSource   bool                `toml:"open_source,omitempty"`
	License      string              `toml:"license,omitempty"`
	Author       string              `toml:"author,omitempty"`
	AuthorURL    string              `toml:"author_url,omitempty"`
	Publisher    string              `toml:"publisher,omitempty"`
	PublisherURL string              `toml:"publisher_url,omitempty"`
	Summary      string              `toml:"summary,omitempty"`
	Description  string              `toml:"description,omitempty"`
	Tags         []string            `toml:"tags,omitempty"`
	Updated      string              `toml:"updated,omitempty"`
	Compose      string              `toml:"compose,omitempty"`
	Binary       *exportBinary       `toml:"binary,omitempty"`
	Options      []exportOption      `toml:"options,omitempty"`
	Volumes      []exportMount       `toml:"volumes,omitempty"`
	Ports        []exportPort        `toml:"ports,omitempty"`
	HealthChecks []exportHealthCheck `toml:"healthchecks,omitempty"`
	Networks     []exportNetwork     `toml:"networks,omitempty"`
	Requires     []string            `toml:"requires,omitempty"`
	Channels     []exportChannel     `toml:"channels,omitempty"`
	Arch         []string            `toml:"arch,omitempty"`
	Databases    []exportDatabase    `toml:"databases,omitempty"`
	Permissions  *exportPermissions  `toml:"permissions,omitempty"`
}

// exportBinary [binary] 段输出结构（字段名与 binaryRaw 对应）
type exportBinary struct {
	URL        string `toml:"url,omitempty"`     // 下载地址（仅在线安装使用，离线安装忽略）
	BinaryPath string `toml:"binary_path"`       // 解压后可执行文件的相对路径
	Symlink    bool   `toml:"symlink,omitempty"` // 是否软链接到 /usr/local/bin
	Unit       string `toml:"unit,omitempty"`    // systemd 单元配置
}

// exportOption options 段输出结构（字段名与 optionRaw 对应）
type exportOption struct {
	Name        string               `toml:"name,omitempty"`
	Key         string               `toml:"key"`
	Label       string               `toml:"label,omitempty"`
	Type        string               `toml:"type,omitempty"`
	Default     any                  `toml:"default,omitempty"`
	Required    bool                 `toml:"required,omitempty"`
	Recommended string               `toml:"recommended,omitempty"`
	Placeholder string               `toml:"placeholder,omitempty"`
	Description string               `toml:"description,omitempty"`
	Group       string               `toml:"group,omitempty"`
	Advanced    bool                 `toml:"advanced,omitempty"`
	Pattern     string               `toml:"pattern,omitempty"`
	Min         *float64             `toml:"min,omitempty"`
	Max         *float64             `toml:"max,omitempty"`
	Options     []exportOptionChoice `toml:"options,omitempty"`
	VisibleWhen string               `toml:"visible_when,omitempty"`
}

// exportOptionChoice 枚举候选项输出结构
type exportOptionChoice struct {
	Value string `toml:"value"`
	Label string `toml:"label,omitempty"`
}

// exportMount volumes 段输出结构（字段名与 mountRaw 对应；uid / gid 以字符串
// 承载，数字 ID 与英文名称两种写法解析端都能识别）
type exportMount struct {
	Host      string `toml:"host"`
	Container string `toml:"container"`
	ReadOnly  bool   `toml:"read_only,omitempty"`
	UID       string `toml:"uid,omitempty"`
	GID       string `toml:"gid,omitempty"`
}

// exportPort ports 段输出结构
type exportPort struct {
	Host      string `toml:"host"`
	Container string `toml:"container,omitempty"`
	Protocol  string `toml:"protocol,omitempty"`
	Type      string `toml:"type,omitempty"`
}

// exportHealthCheck healthchecks 段输出结构
type exportHealthCheck struct {
	Service     string `toml:"service"`
	Type        string `toml:"type,omitempty"`
	Port        string `toml:"port,omitempty"`
	Path        string `toml:"path,omitempty"`
	Host        string `toml:"host,omitempty"`
	Command     string `toml:"command,omitempty"`
	Interval    int    `toml:"interval,omitempty"`
	Timeout     int    `toml:"timeout,omitempty"`
	Retries     int    `toml:"retries,omitempty"`
	StartPeriod int    `toml:"start_period,omitempty"`
}

// exportNetwork networks 段输出结构
type exportNetwork struct {
	Name     string `toml:"name"`
	Driver   string `toml:"driver,omitempty"`
	Subnet   string `toml:"subnet,omitempty"`
	Gateway  string `toml:"gateway,omitempty"`
	External bool   `toml:"external,omitempty"`
	Service  string `toml:"service,omitempty"`
	StaticIP string `toml:"static_ip,omitempty"`
}

// exportChannel channels 段输出结构
type exportChannel struct {
	Name        string `toml:"name"`
	Label       string `toml:"label,omitempty"`
	Image       string `toml:"image,omitempty"`
	Description string `toml:"description,omitempty"`
	Default     bool   `toml:"default,omitempty"`
}

// exportDatabase databases 段输出结构（Env 空槽位全部省略，解析端回退内置名）
type exportDatabase struct {
	Types    []string           `toml:"types,omitempty"`
	Name     string             `toml:"name,omitempty"`
	User     string             `toml:"user,omitempty"`
	Required bool               `toml:"required,omitempty"`
	Env      *exportDatabaseEnv `toml:"env,omitempty"`
}

// exportDatabaseEnv 数据库连接信息绑定的变量名输出结构
type exportDatabaseEnv struct {
	Host     string `toml:"host,omitempty"`
	Port     string `toml:"port,omitempty"`
	Name     string `toml:"name,omitempty"`
	User     string `toml:"user,omitempty"`
	Password string `toml:"password,omitempty"`
}

// exportPermissions permissions 段输出结构
type exportPermissions struct {
	HostNetwork bool     `toml:"host_network,omitempty"`
	Privileged  bool     `toml:"privileged,omitempty"`
	CapAdd      []string `toml:"cap_add,omitempty"`
	SystemFiles []string `toml:"system_files,omitempty"`
	Description string   `toml:"description,omitempty"`
}

// MarshalTOML 把应用描述写回 app.toml（离线导出专用配置文件）。
// 声明段原样回写（与解析端字段一一对应），架构 / 类型 / 版本等由导出方先行改写。
func (s *StoreAppSpec) MarshalTOML() ([]byte, error) {
	out := &exportSpecFile{
		Schema:       s.Schema,
		Ident:        s.Ident,
		Name:         s.Name,
		Version:      s.Version,
		Category:     s.Category,
		Type:         storeExportTypes(s.Types),
		Icon:         s.Icon,
		Homepage:     s.Homepage,
		Repository:   s.Repository,
		OpenSource:   s.OpenSource,
		License:      s.License,
		Author:       s.Author,
		AuthorURL:    s.AuthorURL,
		Publisher:    s.Publisher,
		PublisherURL: s.PublisherURL,
		Summary:      s.Summary,
		Description:  s.Description,
		Tags:         s.Tags,
		Updated:      s.Updated,
		Compose:      s.Compose,
		Requires:     s.Requires,
		Arch:         s.Arch,
	}
	if s.Binary != nil {
		out.Binary = &exportBinary{
			URL:        s.Binary.URL,
			BinaryPath: s.Binary.BinaryPath,
			Symlink:    s.Binary.Symlink,
			Unit:       s.Binary.Unit,
		}
	}
	for _, opt := range s.Options {
		item := exportOption{
			Name:        opt.Name,
			Key:         opt.Key,
			Label:       opt.Label,
			Type:        opt.Type,
			Default:     opt.Default,
			Required:    opt.Required,
			Recommended: opt.Recommended,
			Placeholder: opt.Placeholder,
			Description: opt.Description,
			Group:       opt.Group,
			Advanced:    opt.Advanced,
			Pattern:     opt.Pattern,
			Min:         opt.Min,
			Max:         opt.Max,
			VisibleWhen: opt.VisibleWhen,
		}
		for _, choice := range opt.Options {
			item.Options = append(item.Options, exportOptionChoice{Value: choice.Value, Label: choice.Label})
		}
		out.Options = append(out.Options, item)
	}
	for _, m := range s.Volumes {
		out.Volumes = append(out.Volumes, exportMount{
			Host: m.Host, Container: m.Container, ReadOnly: m.ReadOnly, UID: m.UID, GID: m.GID,
		})
	}
	for _, p := range s.Ports {
		out.Ports = append(out.Ports, exportPort{
			Host: p.Host, Container: p.Container, Protocol: p.Protocol, Type: p.Type,
		})
	}
	for _, hc := range s.HealthChecks {
		out.HealthChecks = append(out.HealthChecks, exportHealthCheck{
			Service: hc.Service, Type: hc.Type, Port: hc.Port, Path: hc.Path, Host: hc.Host,
			Command: hc.Command, Interval: hc.Interval, Timeout: hc.Timeout,
			Retries: hc.Retries, StartPeriod: hc.StartPeriod,
		})
	}
	for _, n := range s.Networks {
		out.Networks = append(out.Networks, exportNetwork{
			Name: n.Name, Driver: n.Driver, Subnet: n.Subnet, Gateway: n.Gateway,
			External: n.External, Service: n.Service, StaticIP: n.StaticIP,
		})
	}
	for _, ch := range s.Channels {
		out.Channels = append(out.Channels, exportChannel{
			Name: ch.Name, Label: ch.Label, Image: ch.Image,
			Description: ch.Description, Default: ch.Default,
		})
	}
	for _, db := range s.Databases {
		if db == nil {
			continue
		}
		item := exportDatabase{
			Types: db.Types, Name: db.Name, User: db.User, Required: db.Required,
		}
		if db.Env.Host != `` || db.Env.Port != `` || db.Env.Name != `` || db.Env.User != `` || db.Env.Password != `` {
			item.Env = &exportDatabaseEnv{
				Host: db.Env.Host, Port: db.Env.Port, Name: db.Env.Name,
				User: db.Env.User, Password: db.Env.Password,
			}
		}
		out.Databases = append(out.Databases, item)
	}
	if s.Permissions.Visible() {
		out.Permissions = &exportPermissions{
			HostNetwork: s.Permissions.HostNetwork,
			Privileged:  s.Permissions.Privileged,
			CapAdd:      s.Permissions.CapAdd,
			SystemFiles: s.Permissions.SystemFiles,
			Description: s.Permissions.Description,
		}
	}
	return toml.Marshal(out)
}

// storeExportTypes 应用类型的输出形态：单类型写字符串（type = "docker"），
// 多类型写数组（type = ["docker", "binary"]）——解析端两种写法都识别，
// 但只声明 [binary] 段而 type 不含 binary 会被拒绝，必须如实回写全部类型。
func storeExportTypes(types []string) any {
	if len(types) == 1 {
		return types[0]
	}
	return types
}
