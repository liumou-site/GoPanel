// timesync_save.go NTP 服务器列表的「只保存」入口（配置导入使用）。
//
// 与 TimeSyncApply 的区别：Apply 会真的去查询 SNTP 并校准本机时钟，
// 而导入的是一份配置，不该顺带改系统时间。这里只做校验 + 落库。
package settings

import (
	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
)

// TimeSyncValidateServers 只校验 NTP 服务器列表（导入预览用，不落库、不校时）。
func TimeSyncValidateServers(servers []string) error {
	_, err := normalizeNTPServers(servers)
	return err
}

// TimeSyncSaveServers 只保存 NTP 服务器列表，**不触发校时**（不改系统时间）。
//
// 单独成函数的原因：配置导入不应该顺带把本机时钟校准一遍 —— 导入的是一份
// 「配置」而不是一条「现在就对时」的指令；用户想校时时会去点「立即同步」。
func TimeSyncSaveServers(servers []string) (*settingsdata.TimeState, error) {
	normalized, err := normalizeNTPServers(servers)
	if err != nil {
		return nil, err
	}
	cfg := loadTimeSyncSettings()
	cfg.Servers = normalized
	if err := saveTimeSyncSettings(cfg); err != nil {
		return nil, err
	}
	state := TimeSyncGetState()
	state.Settings = *cfg
	return state, nil
}
