// store_spec_export.go 应用描述的反向序列化：把规范化后的 StoreAppSpec 写回
// app.toml（离线导出的专用配置文件）。解析端是 appFileRaw（store_spec_raw.go），
// 这里的字段名与之一一对应，保证导出文件可以被 ParseStoreApp 原样解析回来。
package service

import (
	"github.com/pelletier/go-toml/v2"
)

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
		Website:      s.Website,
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
		Dev:          s.DevEnabled,
		DevTag:       s.DevTag,
	}
	if s.Binary != nil {
		out.Binary = &exportBinary{
			URL:        s.Binary.URL,
			BinaryPath: s.Binary.BinaryPath,
			Symlink:    s.Binary.Symlink,
			Unit:       s.Binary.Unit,
			VersionArg: s.Binary.VersionArg,
		}
	}
	if s.Package != nil {
		out.Package = &exportPackage{
			Types:   s.Package.Types,
			Name:    s.Package.Name,
			Service: s.Package.Service,
			DebURL:  s.Package.DebURL,
			RPMURL:  s.Package.RPMURL,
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
			MinLength:   opt.MinLength,
			MaxLength:   opt.MaxLength,
			Charset:     opt.Charset,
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
			Description: p.Description,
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
			Name: ch.Name, Label: ch.Label, Image: ch.Image, Tag: ch.Tag,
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
	if s.AI != nil {
		item := &exportAI{Required: s.AI.Required}
		if s.AI.Env.APIKey != `` || s.AI.Env.BaseURL != `` || s.AI.Env.Model != `` {
			item.Env = &exportAIEnv{
				APIKey: s.AI.Env.APIKey, BaseURL: s.AI.Env.BaseURL, Model: s.AI.Env.Model,
			}
		}
		out.AI = item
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
