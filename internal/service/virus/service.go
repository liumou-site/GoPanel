// service.go 病毒扫描业务：设置、状态聚合、隔离区与上传即时扫描。
package virus

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	virusdata "cnb.cool/liumou178/GoPanel/internal/model/virus"
	virusrepo "cnb.cool/liumou178/GoPanel/internal/repository/virus"
)

// Service 病毒扫描服务（无状态，共享实例）。
type Service struct {
	repo *virusrepo.Repo
}

// Svc 共享服务实例。
var Svc = New()

// New 创建服务。
func New() *Service { return &Service{repo: virusrepo.New()} }

// 路径与默认值
const (
	maxScanFileMB = 2048
	defaultMaxMB  = 20
	defaultConc   = 2
)

// dataDir 本域数据目录（隔离区 / 临时文件）。
func dataDir() string { return filepath.Join(`data`, `virus`) }

// quarantineDir 隔离区目录。
func quarantineDir() string { return filepath.Join(dataDir(), `quarantine`) }

// tempDir 上传扫描临时目录（与隔离区同盘，便于 rename）。
func tempDir() string { return filepath.Join(dataDir(), `tmp`) }

// defaultSetting 默认设置（首次访问时落库）。
func defaultSetting() *virusdata.Setting {
	return &virusdata.Setting{
		Enabled:         virusdata.FlagOn,
		UploadScan:      virusdata.FlagOn,
		Quarantine:      virusdata.FlagOn,
		OversizePolicy:  virusdata.OversizeSkip,
		MaxFileMB:       defaultMaxMB,
		Concurrency:     defaultConc,
		ScanTime:        `03:30`,
		ScheduleEnabled: virusdata.FlagOff,
	}
}

// Settings 读取设置（缺行时按默认值创建）。
func (s *Service) Settings() (*virusdata.Setting, error) {
	m, err := s.repo.Setting(defaultSetting())
	if err != nil {
		return nil, err
	}
	normalizeSetting(m)
	return m, nil
}

// normalizeSetting 把历史 / 手工写入的非法值收敛到合法范围（读路径幂等）。
func normalizeSetting(m *virusdata.Setting) {
	if strings.Compare(m.Enabled, virusdata.FlagOn) != 0 {
		m.Enabled = virusdata.FlagOff
	}
	if strings.Compare(m.UploadScan, virusdata.FlagOn) != 0 {
		m.UploadScan = virusdata.FlagOff
	}
	if strings.Compare(m.Quarantine, virusdata.FlagOn) != 0 {
		m.Quarantine = virusdata.FlagOff
	}
	if strings.Compare(m.ScheduleEnabled, virusdata.FlagOn) != 0 {
		m.ScheduleEnabled = virusdata.FlagOff
	}
	if strings.Compare(m.OversizePolicy, virusdata.OversizeReject) != 0 {
		m.OversizePolicy = virusdata.OversizeSkip
	}
	if m.MaxFileMB < 1 || m.MaxFileMB > maxScanFileMB {
		m.MaxFileMB = defaultMaxMB
	}
	if m.Concurrency < 1 || m.Concurrency > 8 {
		m.Concurrency = defaultConc
	}
	if !validScanTime(m.ScanTime) {
		m.ScanTime = `03:30`
	}
}

// scanTimeRe 每日扫描时间格式 HH:MM（24 小时制）。
var scanTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func validScanTime(v string) bool { return scanTimeRe.MatchString(strings.TrimSpace(v)) }

// SaveSettings 保存设置（未提供的字段保持原值）。
func (s *Service) SaveSettings(patch *virusdata.SettingsSave) (*virusdata.Setting, error) {
	m, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if patch.Enabled != nil {
		m.Enabled = flagValue(*patch.Enabled)
	}
	if patch.UploadScan != nil {
		m.UploadScan = flagValue(*patch.UploadScan)
	}
	if patch.Quarantine != nil {
		m.Quarantine = flagValue(*patch.Quarantine)
	}
	if patch.ScheduleEnabled != nil {
		m.ScheduleEnabled = flagValue(*patch.ScheduleEnabled)
	}
	if patch.OversizePolicy != nil {
		policy := strings.TrimSpace(*patch.OversizePolicy)
		if policy != virusdata.OversizeReject && policy != virusdata.OversizeSkip {
			return nil, berrors.New(berrors.CodeInvalidInput, `超限策略只接受 reject / skip`)
		}
		m.OversizePolicy = policy
	}
	if patch.MaxFileMB != nil {
		if *patch.MaxFileMB < 1 || *patch.MaxFileMB > maxScanFileMB {
			return nil, berrors.New(berrors.CodeInvalidInput, fmt.Sprintf(`单文件上限需在 1-%d MB 之间`, maxScanFileMB))
		}
		m.MaxFileMB = *patch.MaxFileMB
	}
	if patch.Concurrency != nil {
		if *patch.Concurrency < 1 || *patch.Concurrency > 8 {
			return nil, berrors.New(berrors.CodeInvalidInput, `并发数需在 1-8 之间`)
		}
		m.Concurrency = *patch.Concurrency
	}
	if patch.EngineAddress != nil {
		addr := strings.TrimSpace(*patch.EngineAddress)
		if len(addr) > 255 {
			return nil, berrors.New(berrors.CodeInvalidInput, `引擎地址过长`)
		}
		if strings.Compare(addr, ``) != 0 {
			if _, err := NewClient(addr, time.Second); err != nil {
				return nil, berrors.New(berrors.CodeInvalidInput, `引擎地址格式不合法：`+err.Error())
			}
		}
		m.EngineAddress = addr
	}
	if patch.ScanPath != nil {
		path := strings.TrimSpace(*patch.ScanPath)
		if strings.Compare(path, ``) != 0 && !filepath.IsAbs(path) {
			return nil, berrors.New(berrors.CodeInvalidInput, `定时扫描目录必须是绝对路径`)
		}
		m.ScanPath = path
	}
	if patch.ScanTime != nil {
		value := strings.TrimSpace(*patch.ScanTime)
		if !validScanTime(value) {
			return nil, berrors.New(berrors.CodeInvalidInput, `扫描时间格式为 HH:MM（24 小时制）`)
		}
		m.ScanTime = value
	}
	if err = s.repo.SaveSetting(m); err != nil {
		return nil, err
	}
	return m, nil
}

// flagValue 把任意输入收敛为 on / off。
func flagValue(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), virusdata.FlagOn) {
		return virusdata.FlagOn
	}
	return virusdata.FlagOff
}

// Status 聚合页面首屏数据。
func (s *Service) Status() (*virusdata.StatusResult, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	res := &virusdata.StatusResult{
		Settings:          *settings,
		UploadScanEnabled: strings.Compare(settings.Enabled, virusdata.FlagOn) == 0 && strings.Compare(settings.UploadScan, virusdata.FlagOn) == 0,
	}
	res.Engine = s.EngineStatus(settings)
	if res.ScanCount, err = s.repo.CountScans(); err != nil {
		return nil, err
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if res.TodayScanCount, err = s.repo.CountScansSince(uint(today.Unix())); err != nil { // #nosec G115 -- Unix 时间戳为正
		return nil, err
	}
	if res.QuarantineCount, err = s.repo.CountQuarantine(); err != nil {
		return nil, err
	}
	if res.InfectedTotal, err = s.repo.SumInfected(); err != nil {
		return nil, err
	}
	last, err := s.repo.LastScan()
	if err != nil {
		return nil, err
	}
	if last != nil {
		res.LastScanAt = last.Created
		res.LastScanStatus = last.Status
		res.LastScanTarget = last.Target
		res.LastScanInfected = last.Infected
	}
	return res, nil
}
