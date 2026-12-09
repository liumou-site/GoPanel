// transfer.go 系统配置导入导出：可迁移项清单、导出组装与「当前值」采集。
//
// 设计取舍：
//   - **只导出面板设置**。config.toml 里的白名单类配置（终端 allow_ips、文件管理
//     根目录、路径围栏）按安全边界只能由宿主机 shell 修改，进不了配置包；业务数据
//     用全量备份（/api/backup）；安全入口、IP 白名单、终端安全码、API 密钥属于
//     凭据类，一律不导出。
//   - **导出值与运行期模型分离**（见 model/settings/transfer.go）：只带可迁移的
//     配置值，不带 UpdatedAt、上次同步记录、上传文件名等本机状态。
//   - 当前值与包内值用**同一套摘要函数**渲染，预览里才能直接比对「是否相同」。
package settings

import (
	"runtime"
	"strings"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// transferItem 一个可迁移配置项的元信息（导出 / 预览 / 应用共用一份）。
type transferItem struct {
	// key 配置项键（model/settings.TransferKey*）
	key string
	// label 中文名（预览与错误提示都用它）
	label string
	// present 包内是否包含该项
	present func(*settingsdata.TransferSettings) bool
	// summary 值摘要（当前值与包内值共用，保证可直接比对）
	summary func(*settingsdata.TransferSettings) string
}

// transferItems 可迁移配置项清单（顺序即前端展示顺序）。
var transferItems = []transferItem{
	{
		key:     settingsdata.TransferKeyAccess,
		label:   `访问地址`,
		present: func(s *settingsdata.TransferSettings) bool { return s.Access != nil },
		summary: func(s *settingsdata.TransferSettings) string {
			if s.Access == nil {
				return ``
			}
			return transferText(s.Access.Address, `（未配置）`)
		},
	},
	{
		key:     settingsdata.TransferKeyDNS,
		label:   `自定义 DNS`,
		present: func(s *settingsdata.TransferSettings) bool { return s.DNS != nil },
		summary: func(s *settingsdata.TransferSettings) string {
			if s.DNS == nil {
				return ``
			}
			if !s.DNS.Enabled {
				return `未启用`
			}
			return `启用：` + strings.Join(s.DNS.Servers, `、`)
		},
	},
	{
		key:     settingsdata.TransferKeyLoginBg,
		label:   `登录背景`,
		present: func(s *settingsdata.TransferSettings) bool { return s.LoginBg != nil },
		summary: func(s *settingsdata.TransferSettings) string {
			if s.LoginBg == nil {
				return ``
			}
			if !s.LoginBg.Enabled {
				return `未启用`
			}
			source := `外链 ` + transferText(s.LoginBg.URL, `（空）`)
			if strings.Compare(settingsdata.NormalizeLoginBgSource(s.LoginBg.Source), settingsdata.LoginBgSourceUpload) == 0 {
				source = `本地上传 ` + transferText(s.LoginBg.File, `（空）`)
			}
			return `启用：` + source
		},
	},
	{
		key:     settingsdata.TransferKeyTimeSync,
		label:   `时间同步`,
		present: func(s *settingsdata.TransferSettings) bool { return s.TimeSync != nil },
		summary: func(s *settingsdata.TransferSettings) string {
			if s.TimeSync == nil {
				return ``
			}
			return transferText(strings.Join(s.TimeSync.Servers, `、`), `（未配置）`)
		},
	},
	{
		key:     settingsdata.TransferKeyImageMirror,
		label:   `镜像站`,
		present: func(s *settingsdata.TransferSettings) bool { return s.ImageMirror != nil },
		summary: func(s *settingsdata.TransferSettings) string {
			if s.ImageMirror == nil {
				return ``
			}
			if len(s.ImageMirror.Mirrors) > 0 {
				normalized := make([]string, 0, len(s.ImageMirror.Mirrors))
				for _, mirror := range s.ImageMirror.Mirrors {
					normalized = append(normalized, containersvc.NormalizeImageMirror(mirror))
				}
				return strings.Join(normalized, `、`)
			}
			if s.ImageMirror.Custom {
				return `（已清空，拉取直连）`
			}
			return `（自动站点池）`
		},
	},
}

// currentTransferSettings 采集本机当前配置（与导出包同结构，便于逐项比对）。
func currentTransferSettings() settingsdata.TransferSettings {
	access := AccessGet()
	dns := DnsSettingsGet()
	if dns == nil {
		dns = defaultDnsSettings()
	}
	bg := LoginBgSettingsGet()
	if bg == nil {
		bg = &settingsdata.LoginBgSettings{}
	}
	ntp := loadTimeSyncSettings()
	mirror := containersvc.ImageMirrorGet()
	return settingsdata.TransferSettings{
		Access: &settingsdata.TransferAccess{Address: access.Address},
		DNS:    &settingsdata.TransferDNS{Enabled: dns.Enabled, Servers: append([]string{}, dns.Servers...)},
		LoginBg: &settingsdata.TransferLoginBg{
			Enabled: bg.Enabled, Source: bg.Source, URL: bg.URL, File: bg.File, Mask: bg.Mask,
		},
		TimeSync: &settingsdata.TransferTimeSync{Servers: append([]string{}, ntp.Servers...)},
		ImageMirror: &settingsdata.TransferImageMirror{
			Mirrors: append([]string{}, mirror.Mirrors...),
			Custom:  mirror.Custom,
		},
	}
}

// TransferExport 组装当前面板的配置包。
func TransferExport() *settingsdata.TransferDoc {
	return &settingsdata.TransferDoc{
		Kind:         settingsdata.TransferKind,
		Version:      settingsdata.TransferVersion,
		ExportedAt:   time.Now().Unix(),
		PanelVersion: transferPanelVersion(),
		Source: settingsdata.TransferSource{
			DBType: transferDBDialect(),
			OS:     runtime.GOOS,
			Arch:   runtime.GOARCH,
		},
		Settings: currentTransferSettings(),
		Excluded: transferExcluded(),
	}
}

// transferExcluded 明确不导出的项与原因（导入时原样回显，避免「以为导全了」）。
func transferExcluded() []string {
	return []string{
		`config.toml 中的白名单类配置（[terminal] allow_ips、[filemanager] root、` +
			`[pathguard] dirs）：按安全边界只能由宿主机 shell 修改`,
		`安全敏感项（安全入口路径、IP 白名单、宿主机终端安全码、堡垒机凭据、API 密钥）：刻意不进配置包`,
		`业务数据（站点、证书、数据库、用户、任务记录等）：请用「软件升级 → 全量数据备份」`,
		`登录背景的上传图片文件：只导出配置引用，换机后需重新上传`,
	}
}

// transferPanelVersion 面板版本（取不到时返回 unknown，不猜值）。
func transferPanelVersion() string {
	if about := upgradesvc.UpgradeSvc.About(); strings.Compare(about.Version, ``) != 0 {
		return about.Version
	}
	return `unknown`
}

// transferDBDialect 当前数据库类型（导入侧据此提示业务数据不在包内）。
func transferDBDialect() string {
	db, err := store.GetDB()
	if err != nil || db == nil {
		return `unknown`
	}
	return db.Name()
}

// transferText 空值兜底文案。
func transferText(value, empty string) string {
	text := strings.TrimSpace(value)
	if strings.Compare(text, ``) == 0 {
		return empty
	}
	return text
}
