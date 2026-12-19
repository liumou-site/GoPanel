// feature.go 堡垒机功能总开关（config.toml [bastion] enabled）。
//
// 堡垒机允许面板使用托管凭据向远端主机发起 SSH，属于横向移动的高风险入口，
// 因此默认 fail-closed 关闭。开关只接受宿主机侧配置（配置文件 / 环境变量），
// 不提供网页端或 API 修改入口：开启必须登录宿主机后台终端编辑配置。
package bastion

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"go.uber.org/zap"
)

// defaultBastionConfigFile 未拿到配置文件路径时用于提示的默认主配置路径。
const defaultBastionConfigFile = `/etc/gopanel/config.toml`

// ErrDisabled 堡垒机功能未开启。所有对外错误都通过 %w 包装它，
// 方便 handler / 调用方用 errors.Is 判断并返回明确的禁用提示。
var ErrDisabled = errors.New(`堡垒机功能未启用`)

type featureState struct {
	enabled    bool
	configFile string
}

var (
	featureMu sync.RWMutex
	feature   featureState
)

// FeatureView 堡垒机功能开关状态（概览接口与页面禁用提示使用）。
type FeatureView struct {
	Enabled        bool   `json:"enabled"`                   // 是否启用堡垒机
	ConfigFile     string `json:"config_file,omitempty"`     // 生效的配置文件路径（宿主机终端修改）
	DisabledReason string `json:"disabled_reason,omitempty"` // 未启用时的开启方式提示
}

// ConfigureFeature 注入堡垒机功能开关（启动期与配置热加载时调用）。
//
// 从开启切到关闭时立即终止全部在线会话、作废未使用票据与已通过的安全码门禁，
// 避免关闭后已有连接继续复用，或旧票据在短暂窗口内建立新连接。
func ConfigureFeature(enabled bool, configFile string) {
	configFile = strings.TrimSpace(configFile)
	featureMu.Lock()
	wasEnabled := feature.enabled
	feature.enabled = enabled
	feature.configFile = configFile
	featureMu.Unlock()
	if wasEnabled == enabled {
		return
	}
	if enabled {
		logger.Info(`堡垒机功能已启用`, zap.String(`config_file`, FeatureConfigFile()))
		return
	}
	closed := closeActiveSessionsForDisable()
	logger.Warn(`堡垒机功能已关闭，相关接口与终端连接已禁用`,
		zap.String(`config_file`, FeatureConfigFile()), zap.Int(`closed_sessions`, closed))
}

// FeatureEnabled 返回堡垒机功能当前是否开启（默认 false，未注入配置前 fail-closed）。
func FeatureEnabled() bool {
	featureMu.RLock()
	defer featureMu.RUnlock()
	return feature.enabled
}

// FeatureConfigFile 返回当前生效配置文件路径（空时回退默认主配置路径）。
func FeatureConfigFile() string {
	featureMu.RLock()
	file := feature.configFile
	featureMu.RUnlock()
	if strings.Compare(file, ``) == 0 {
		return defaultBastionConfigFile
	}
	return file
}

// FeatureDisabledMessage 返回未开启时给管理员的完整提示（含宿主机终端修改方法）。
func FeatureDisabledMessage() string {
	return fmt.Sprintf(`堡垒机功能未启用（[bastion] enabled = false），请登录宿主机后台终端修改配置文件 %s：将 [bastion] enabled 设为 true 后保存生效（网页端不提供该开关）`, FeatureConfigFile())
}

// RequireFeatureEnabled 功能开关断言：关闭时返回包装 ErrDisabled 的错误。
func RequireFeatureEnabled() error {
	if FeatureEnabled() {
		return nil
	}
	return fmt.Errorf(`%w：请登录宿主机后台终端修改配置文件 %s，将 [bastion] enabled 设为 true 后保存生效（网页端不提供该开关）`,
		ErrDisabled, FeatureConfigFile())
}

// FeatureStatus 返回功能开关状态视图（禁用时附带配置指引）。
func FeatureStatus() FeatureView {
	enabled := FeatureEnabled()
	view := FeatureView{Enabled: enabled, ConfigFile: FeatureConfigFile()}
	if !enabled {
		view.DisabledReason = FeatureDisabledMessage()
	}
	return view
}

// closeActiveSessionsForDisable 关闭在线会话并清空票据 / 门禁内存态，返回关闭的会话数。
func closeActiveSessionsForDisable() int {
	list := onlineSessions.List()
	for _, live := range list {
		live.Close(bastiondata.CloseByAdmin)
	}
	ticketMu.Lock()
	connectTickets = map[string]connectTicket{}
	ticketMu.Unlock()
	monitorTicketMu.Lock()
	monitorTickets = map[string]monitorTicket{}
	monitorTicketMu.Unlock()
	clearAllGatePassed()
	return len(list)
}
