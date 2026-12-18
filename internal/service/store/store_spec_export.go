// store_spec_export.go 应用描述的反向序列化：把规范化后的 StoreAppSpec 写回
// app.toml（离线导出的专用配置文件）。解析端是 appFileRaw（store_spec_raw.go），
// 这里的字段名与之一一对应，保证导出文件可以被 ParseStoreApp 原样解析回来。
package service

import (
	"strings"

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
		EngineMirror: s.EngineMirror,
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
			item.Options = append(item.Options, exportOptionChoice(choice))
		}
		out.Options = append(out.Options, item)
	}
	for _, m := range s.Volumes {
		out.Volumes = append(out.Volumes, exportMount{
			Host: m.Host, Container: m.Container, ReadOnly: m.ReadOnly, UID: m.UID, GID: m.GID,
		})
	}
	for _, p := range s.Ports {
		out.Ports = append(out.Ports, exportPort(p))
	}
	for _, hc := range s.HealthChecks {
		out.HealthChecks = append(out.HealthChecks, exportHealthCheck(hc))
	}
	seenNetwork := make(map[string]struct{}, len(s.Networks))
	for _, n := range s.Networks {
		item := exportNetwork{
			Name: n.Name, Service: n.Service, StaticIP: n.StaticIP,
			AttachAll: n.AttachAll, Aliases: n.Aliases,
		}
		// 同一网络的网络级配置只在首条输出，后续条目仅补充服务挂载，
		// 解析时省略的网络级字段自动继承首条，避免重复冗长配置。
		if _, dup := seenNetwork[n.Name]; !dup {
			seenNetwork[n.Name] = struct{}{}
			item.Driver, item.Subnet, item.Gateway = n.Driver, n.Subnet, n.Gateway
			item.External = n.External
		}
		out.Networks = append(out.Networks, item)
	}
	for _, ch := range s.Channels {
		out.Channels = append(out.Channels, exportChannel(ch))
	}
	for _, db := range s.Databases {
		if db == nil {
			continue
		}
		item := exportDatabase{
			Types: db.Types, Name: db.Name, User: db.User, Required: db.Required,
		}
		if strings.Compare(db.Env.Host, ``) != 0 || strings.Compare(db.Env.Port, ``) != 0 || strings.Compare(db.Env.Name, ``) != 0 || strings.Compare(db.Env.User, ``) != 0 || strings.Compare(db.Env.Password, ``) != 0 {
			item.Env = &exportDatabaseEnv{
				Host: db.Env.Host, Port: db.Env.Port, Name: db.Env.Name,
				User: db.Env.User, Password: db.Env.Password,
			}
		}
		out.Databases = append(out.Databases, item)
	}
	if s.AI != nil {
		item := &exportAI{Required: s.AI.Required}
		if strings.Compare(s.AI.Env.APIKey, ``) != 0 || strings.Compare(s.AI.Env.BaseURL, ``) != 0 || strings.Compare(s.AI.Env.Model, ``) != 0 {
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
