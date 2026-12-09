// login_bg.go 登录页背景设置：配置持久化 + 上传图片落盘。
//
// 与 dns.go 同一套「表驱动」写法：配置按组存于框架 KV（`system.login_bg`），
// 内存缓存避免登录页每次请求都查库。图片落在面板配置目录下的
// `data/settings/login-bg/`，写入时带内容嗅探与体积校验（见 login_bg_upload.go）。
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	loginBgKVKey  = `system.login_bg`
	loginBgKVType = `system`
	// DefaultLoginBgMask 默认遮罩浓度：既能辨认壁纸，又保证表单文字可读
	DefaultLoginBgMask = 40
)

var (
	loginBgMu     sync.RWMutex
	loginBgCache  *settingsdata.LoginBgSettings
	loginBgLoaded bool
)

// defaultLoginBgSettings 默认配置：不启用自定义背景（登录页用内置光斑背景）。
func defaultLoginBgSettings() *settingsdata.LoginBgSettings {
	return &settingsdata.LoginBgSettings{
		Enabled: false,
		Source:  settingsdata.LoginBgSourceURL,
		Mask:    DefaultLoginBgMask,
	}
}

// LoginBgSettingsGet 读取当前配置（未加载时从 KV 载入，库不可用时回退默认值）。
func LoginBgSettingsGet() *settingsdata.LoginBgSettings {
	loginBgMu.RLock()
	cached, loaded := loginBgCache, loginBgLoaded
	loginBgMu.RUnlock()
	if loaded && cached != nil {
		return cached
	}
	loginBgMu.Lock()
	defer loginBgMu.Unlock()
	if loginBgLoaded {
		return loginBgCache
	}
	loginBgCache = loadLoginBgSettings()
	loginBgLoaded = true
	return loginBgCache
}

// loadLoginBgSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadLoginBgSettings() *settingsdata.LoginBgSettings {
	raw, ok, err := kvrepo.New().GetValue(loginBgKVType, loginBgKVKey)
	if err != nil || !ok || strings.Compare(strings.TrimSpace(raw), ``) == 0 {
		return defaultLoginBgSettings()
	}
	cfg := defaultLoginBgSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil {
		return defaultLoginBgSettings()
	}
	normalizeLoginBg(cfg)
	return cfg
}

// normalizeLoginBg 归一化来源与遮罩，避免脏数据（手工改库/旧版本数据）带进来。
func normalizeLoginBg(cfg *settingsdata.LoginBgSettings) {
	cfg.Source = settingsdata.NormalizeLoginBgSource(cfg.Source)
	cfg.Mask = settingsdata.NormalizeLoginBgMask(cfg.Mask)
	if cfg.Mask == 0 && strings.Compare(cfg.Source, ``) == 0 {
		cfg.Mask = DefaultLoginBgMask
	}
}

// saveLoginBgSettings 写入 KV 并刷新内存缓存。
//
// KV 写失败（数据库未就绪 / 短暂不可用）时**仍写内存缓存**并把错误回给调用方：
// 安装向导阶段不该让「保存设置」变成硬失败，界面拿到的是看起来已生效的结果；
// 库恢复后下一次保存会正常落库。
func saveLoginBgSettings(cfg *settingsdata.LoginBgSettings) error {
	normalizeLoginBg(cfg)
	cfg.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	err = kvrepo.New().SetValue(loginBgKVType, loginBgKVKey, string(raw), `json`)
	setLoginBgCache(cfg)
	return err
}

// LoginBgSave 保存配置（启用前校验图片是否可用，见返回的 error 文案）。
//
// 返回值为保存后的配置视图，供 handler 直接回吐给前端。
func LoginBgSave(req *settingsdata.LoginBgSaveRequest, onlyURL bool) (*settingsdata.LoginBgSettings, error) {
	currentCfg := LoginBgSettingsGet()
	if currentCfg == nil {
		currentCfg = &settingsdata.LoginBgSettings{}
	}
	current := *currentCfg
	current.Enabled = req.Enabled
	current.Mask = settingsdata.NormalizeLoginBgMask(req.Mask)
	source := settingsdata.NormalizeLoginBgSource(req.Source)
	// 上传模式只能通过上传接口切换：本接口保持已上传的文件不变，
	// 否则用户在「外链」页签填了地址再切回上传，会把原图悄悄丢掉。
	if strings.EqualFold(source, settingsdata.LoginBgSourceUpload) && strings.Compare(current.File, ``) == 0 {
		return nil, errLoginBgNoUpload
	}
	current.Source = source
	if strings.EqualFold(source, settingsdata.LoginBgSourceURL) {
		if strings.Compare(strings.TrimSpace(req.URL), ``) == 0 && strings.Compare(current.URL, ``) == 0 {
			return nil, errLoginBgNoURL
		}
		if strings.Compare(strings.TrimSpace(req.URL), ``) != 0 {
			checked, err := settingsdata.ValidateLoginBgURL(req.URL)
			if err != nil {
				return nil, err
			}
			current.URL = checked
		}
	}
	if current.Enabled && !loginBgReady(&current) {
		return nil, errLoginBgNoImage
	}
	if err := saveLoginBgSettings(&current); err != nil {
		return nil, err
	}
	return &current, nil
}

// LoginBgClear 清除背景：停止启用并删除已上传文件（配置里保留外链地址以备改回）。
func LoginBgClear() (*settingsdata.LoginBgSettings, error) {
	currentCfg := LoginBgSettingsGet()
	if currentCfg == nil {
		currentCfg = &settingsdata.LoginBgSettings{}
	}
	current := *currentCfg
	current.Enabled = false
	if err := removeLoginBgFile(current.File); err != nil {
		return nil, err
	}
	current.File = ``
	if err := saveLoginBgSettings(&current); err != nil {
		return nil, err
	}
	return &current, nil
}

// LoginBgEffectiveURL 登录页实际使用的图片地址：未启用/未配置时返回空串。
//
// 外链直接回原地址；本地上传回面板匿名接口地址（带缓存戳）。
func LoginBgEffectiveURL() string {
	cfg := LoginBgSettingsGet()
	if cfg == nil || !cfg.Enabled {
		return ``
	}
	return loginBgURLOf(cfg)
}

// loginBgURLOf 按配置计算图片地址（不判断启用状态）。
func loginBgURLOf(cfg *settingsdata.LoginBgSettings) string {
	if strings.EqualFold(cfg.Source, settingsdata.LoginBgSourceUpload) {
		if strings.Compare(cfg.File, ``) == 0 {
			return ``
		}
		return settingsdata.LoginBgImageURL(cfg.UpdatedAt)
	}
	return cfg.URL
}

// loginBgReady 配置里是否有可用的图片（决定能否启用）。
func loginBgReady(cfg *settingsdata.LoginBgSettings) bool {
	if strings.EqualFold(cfg.Source, settingsdata.LoginBgSourceUpload) {
		_, err := os.Stat(loginBgFilePath(cfg.File))
		return err == nil
	}
	return strings.Compare(cfg.URL, ``) != 0
}

// setLoginBgCache 直接写内存缓存（测试注入配置用，生产路径一律走 saveLoginBgSettings）。
func setLoginBgCache(cfg *settingsdata.LoginBgSettings) {
	loginBgMu.Lock()
	loginBgCache = cfg
	loginBgLoaded = true
	loginBgMu.Unlock()
}

// resetLoginBgCache 清空内存缓存（测试隔离用：KV 在无数据库时读不到写入的值）。
func resetLoginBgCache() { //nolint:unused // 仅供单元测试使用
	loginBgMu.Lock()
	loginBgCache = nil
	loginBgLoaded = false
	loginBgMu.Unlock()
}

// loginBgFilePath 已上传背景图的绝对路径（file 为空时返回目录本身）。
func loginBgFilePath(file string) string {
	return filepath.Join(loginBgDir(), filepath.Base(strings.TrimSpace(file)))
}
