// transfer_apply.go 单个配置项的校验与应用。
//
// 与 transfer_import.go 分开的原因：那边是「包的解析与整体流程」，这边是
// 「每一项具体怎么校验、怎么落库」。应用一律走各设置组自己的保存函数，
// 复用其校验与缓存刷新 —— 配置导入不绕过任何一道既有约束。
package settings

import (
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/settings/container"
)

// transferValidate 校验单个配置项：skip 表示本机条件不满足（不阻断其它项），
// error 表示值本身非法。
func transferValidate(key string, s *settingsdata.TransferSettings) (string, error) {
	switch key {
	case settingsdata.TransferKeyAccess:
		if s.Access == nil {
			return ``, nil
		}
		_, err := ValidateAccessAddress(s.Access.Address)
		return ``, err
	case settingsdata.TransferKeyDNS:
		if s.DNS == nil {
			return ``, nil
		}
		servers, err := NormalizeServers(s.DNS.Servers)
		if err != nil {
			return ``, err
		}
		if s.DNS.Enabled && len(servers) == 0 {
			return ``, fmt.Errorf(`启用自定义 DNS 时至少需要一个服务器地址`)
		}
		return ``, nil
	case settingsdata.TransferKeyLoginBg:
		return transferValidateLoginBg(s.LoginBg)
	case settingsdata.TransferKeyTimeSync:
		if s.TimeSync == nil {
			return ``, nil
		}
		return ``, TimeSyncValidateServers(s.TimeSync.Servers)
	case settingsdata.TransferKeyImageMirror:
		if s.ImageMirror == nil {
			return ``, nil
		}
		if s.ImageMirror.Custom {
			_, err := containersvc.NormalizeImageMirrorPool(s.ImageMirror.Mirrors)
			return ``, err
		}
		return ``, nil
	default:
		return ``, fmt.Errorf(`未知配置项：%s`, key)
	}
}

// transferValidateLoginBg 登录背景的额外约束：外链要合法，本地上传要真有文件。
func transferValidateLoginBg(bg *settingsdata.TransferLoginBg) (string, error) {
	if bg == nil {
		return ``, nil
	}
	if strings.Compare(settingsdata.NormalizeLoginBgSource(bg.Source), settingsdata.LoginBgSourceUpload) == 0 {
		if strings.Compare(strings.TrimSpace(bg.File), ``) == 0 {
			return ``, fmt.Errorf(`登录背景为本地上传却缺少文件名`)
		}
		currentBg := LoginBgSettingsGet()
		if currentBg == nil {
			currentBg = &settingsdata.LoginBgSettings{}
		}
		if strings.Compare(currentBg.File, bg.File) != 0 || !LoginBgFileExists(bg.File) {
			return `本机没有这个背景图文件（配置包不含图片），请在「登录背景」页重新上传`, nil
		}
		return ``, nil
	}
	url := strings.TrimSpace(bg.URL)
	if strings.Compare(url, ``) == 0 {
		if bg.Enabled {
			return ``, fmt.Errorf(`启用登录背景时外链地址不能为空`)
		}
		return ``, nil
	}
	if _, err := settingsdata.ValidateLoginBgURL(url); err != nil {
		return ``, err
	}
	return ``, nil
}

// transferApplyItem 落库 / 应用单个配置项（调用各设置组自己的保存函数，
// 复用其校验与缓存刷新，配置导入不会绕过任何一道既有约束）。
func transferApplyItem(key string, s *settingsdata.TransferSettings) error {
	switch key {
	case settingsdata.TransferKeyAccess:
		return AccessSave(s.Access.Address)
	case settingsdata.TransferKeyDNS:
		_, err := DnsSaveAndApply(&settingsdata.SaveRequest{
			Enabled: s.DNS.Enabled, Servers: s.DNS.Servers,
		})
		return err
	case settingsdata.TransferKeyLoginBg:
		_, err := LoginBgSave(&settingsdata.LoginBgSaveRequest{
			Enabled: s.LoginBg.Enabled,
			Source:  s.LoginBg.Source,
			URL:     s.LoginBg.URL,
			Mask:    s.LoginBg.Mask,
		}, true)
		return err
	case settingsdata.TransferKeyTimeSync:
		_, err := TimeSyncSaveServers(s.TimeSync.Servers)
		return err
	case settingsdata.TransferKeyImageMirror:
		if s.ImageMirror.Custom {
			_, err := containersvc.ImageMirrorSavePool(s.ImageMirror.Mirrors)
			return err
		}
		_, err := containersvc.ImageMirrorResetPool()
		return err
	default:
		return fmt.Errorf(`未知配置项：%s`, key)
	}
}
