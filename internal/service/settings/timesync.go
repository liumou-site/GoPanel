// timesync.go 手动时间同步：SNTP 查询（默认 ntp.aliyun.com，可自定义）+ 应用系统时间。
//
// 同步流程：逐个尝试配置的 NTP 服务器（UDP 查询，不依赖本机 NTP 客户端）→
// 把系统时钟校准为服务器时间（timedatectl set-time，NTP 自动同步开启时先关闭
// 再重试；无 systemd 回退 date -u -s）→ 尽力写 RTC（hwclock -w，失败忽略）→
// 服务器列表与最近同步记录落 KV（system.timesync）。
package settings

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	settingsdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/settings"

	kvrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/kv"
)

const (
	timesyncKVType   = `system`
	timesyncKVKey    = `system.timesync`
	defaultNTPServer = `ntp.aliyun.com`
	// MaxNTPServers 单个配置最多允许的 NTP 服务器数量
	MaxNTPServers = 3
	// ntpQueryTimeout 单次 SNTP 查询超时
	ntpQueryTimeout = 3 * time.Second
)

// timesyncMu 串行化同步操作（避免并发 set-time）
var timesyncMu sync.Mutex

// defaultTimeSyncSettings 默认配置：阿里云 NTP
func defaultTimeSyncSettings() *settingsdata.TimeSyncSettings {
	return &settingsdata.TimeSyncSettings{Servers: []string{defaultNTPServer}}
}

// loadTimeSyncSettings 从 KV 读取配置；无记录 / 解析失败回退默认值。
func loadTimeSyncSettings() *settingsdata.TimeSyncSettings {
	raw, ok, err := kvrepo.New().GetValue(timesyncKVType, timesyncKVKey)
	if err != nil || !ok || strings.TrimSpace(raw) == `` {
		return defaultTimeSyncSettings()
	}
	cfg := defaultTimeSyncSettings()
	if jerr := json.Unmarshal([]byte(raw), cfg); jerr != nil || len(cfg.Servers) == 0 {
		return defaultTimeSyncSettings()
	}
	return cfg
}

// saveTimeSyncSettings 写入 KV。
func saveTimeSyncSettings(cfg *settingsdata.TimeSyncSettings) error {
	if len(cfg.Servers) == 0 {
		cfg.Servers = []string{defaultNTPServer}
	}
	cfg.UpdatedAt = time.Now().Unix()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return kvrepo.New().SetValue(timesyncKVType, timesyncKVKey, string(raw), `json`)
}

// normalizeNTPServers 清洗并校验 NTP 服务器列表（host 或 host:port，1-3 个，去重）。
func normalizeNTPServers(servers []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(servers))
	for _, raw := range servers {
		s := strings.TrimSpace(raw)
		if s == `` {
			continue
		}
		if _, _, err := splitNTPHost(s); err != nil {
			return nil, err
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(`至少需要填写一个 NTP 服务器`)
	}
	if len(out) > MaxNTPServers {
		return nil, fmt.Errorf(`NTP 服务器数量最多 %d 个`, MaxNTPServers)
	}
	return out, nil
}

// TimeSyncGetState 组装时间与同步状态视图。
func TimeSyncGetState() *settingsdata.TimeState {
	cfg := loadTimeSyncSettings()
	service := ntpServiceName()
	return &settingsdata.TimeState{
		Now:        time.Now().Format(`2006-01-02 15:04:05`),
		UTC:        time.Now().UTC().Format(`2006-01-02 15:04:05`),
		Timezone:   currentTimezone(),
		NTPActive:  ntpActive(service != ``),
		NTPService: service,
		Settings:   *cfg,
		Warnings:   []string{},
	}
}

// TimeSyncTest 单服务器连通性测试（只查询偏移，不改系统时间）。
func TimeSyncTest(server string) *settingsdata.TimeSyncTestResult {
	fail := func(err error) *settingsdata.TimeSyncTestResult {
		return &settingsdata.TimeSyncTestResult{Server: server, OK: false, Error: err.Error()}
	}
	servers, err := normalizeNTPServers([]string{server})
	if err != nil {
		return fail(err)
	}
	res, err := sntpQuery(servers[0], ntpQueryTimeout)
	if err != nil {
		return fail(err)
	}
	return &settingsdata.TimeSyncTestResult{
		Server:   res.Server,
		OK:       true,
		OffsetMs: res.Offset.Milliseconds(),
		RTTMs:    res.RTT.Milliseconds(),
	}
}

// TimeSyncApply 手动同步：SNTP 查询 → 应用系统时间 → 保存配置与同步记录。
// 请求带 servers 时先保存为新配置（留空沿用已保存配置，均无时用默认值）。
func TimeSyncApply(req *settingsdata.TimeSyncRequest) (*settingsdata.TimeState, error) {
	timesyncMu.Lock()
	defer timesyncMu.Unlock()
	cfg := loadTimeSyncSettings()
	if req != nil && len(req.Servers) > 0 {
		normalized, err := normalizeNTPServers(req.Servers)
		if err != nil {
			return nil, err
		}
		cfg.Servers = normalized
	}
	if len(cfg.Servers) == 0 {
		cfg.Servers = []string{defaultNTPServer}
	}

	// 逐个尝试，取第一个响应成功的服务器
	var res *sntpResult
	var lastErr error
	for _, server := range cfg.Servers {
		r, err := sntpQuery(server, ntpQueryTimeout)
		if err == nil {
			res = r
			break
		}
		lastErr = err
	}
	if res == nil {
		return nil, fmt.Errorf(`NTP 同步失败（%s）：%v`, strings.Join(cfg.Servers, `、`), lastErr)
	}
	if err := applySystemTime(res); err != nil {
		return nil, err
	}
	warnings := []string{}
	cfg.LastServer = res.Server
	cfg.OffsetMs = res.Offset.Milliseconds()
	cfg.LastSync = time.Now().Format(`2006-01-02 15:04:05`)
	if err := saveTimeSyncSettings(cfg); err != nil {
		warnings = append(warnings, `同步成功但保存配置失败：`+err.Error())
	}
	st := TimeSyncGetState()
	st.Settings = *cfg
	st.Warnings = warnings
	return st, nil
}

// applySystemTime 把系统时钟校准为服务器时间。
// 有 systemd 时优先 timedatectl set-time（NTP 自动同步开启会拒绝手动设置，
// 先 set-ntp false 再重试，并在结果里提示）；无 systemd 回退 date -u -s @epoch；
// 成功后尽力写 RTC（hwclock -w，失败忽略）。
func applySystemTime(res *sntpResult) error {
	// t3 是服务器时钟刻度的时刻，减去偏移落到本机刻度后即为目标本地时间
	target := res.ServerAt.Add(-res.Offset).In(time.Local)
	ts := target.Format(`2006-01-02 15:04:05`)
	epoch := strconv.FormatInt(target.Unix(), 10)

	if sysLookPath(`timedatectl`) != `` {
		if _, err := sysRun(`timedatectl`, `set-time`, ts); err == nil {
			syncRTC()
			return nil
		}
		if _, err := sysRun(`timedatectl`, `set-ntp`, `false`); err != nil {
			return fmt.Errorf(`关闭系统 NTP 自动同步失败：%v`, err)
		}
		if _, err := sysRun(`timedatectl`, `set-time`, ts); err == nil {
			syncRTC()
			return nil
		}
	}
	if _, err := sysRun(`date`, `-u`, `-s`, `@`+epoch); err != nil {
		return fmt.Errorf(`设置系统时间失败（timedatectl 与 date 均不可用）：%v`, err)
	}
	syncRTC()
	return nil
}

// syncRTC 尽力把系统时钟写入 RTC（无 hwclock 或写入失败时忽略）。
func syncRTC() {
	if sysLookPath(`hwclock`) != `` {
		_, _ = sysRun(`hwclock`, `-w`)
	}
}

// ntpServiceName 系统 NTP 服务名（timedatectl show 的 NTPService 属性，无则空）。
func ntpServiceName() string {
	if sysLookPath(`timedatectl`) == `` {
		return ``
	}
	out, err := sysRun(`timedatectl`, `show`, `-p`, `NTPService`, `--value`)
	if err != nil {
		return ``
	}
	return strings.TrimSpace(out)
}

// ntpActive 系统 NTP 自动同步是否开启（timedatectl show 的 NTP 属性）。
func ntpActive(hasTimedatectl bool) bool {
	if !hasTimedatectl {
		return false
	}
	out, err := sysRun(`timedatectl`, `show`, `-p`, `NTP`, `--value`)
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == `yes`
}
