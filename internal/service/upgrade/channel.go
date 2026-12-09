// channel.go 更新通道（stable 稳定版 / dev 开发版）。
//
// 通道决定版本检测的筛选策略：
//
//	stable : 只取正式发布版本（跳过 prerelease），适合生产环境
//	dev    : 包含预发布版本（prerelease），可提前体验新功能
//
// 通道选择持久化于配置目录的 upgrade_channel.json（删除该文件即恢复默认），
// 默认通道优先级：面板内已持久化的选择 > 环境变量 GOPANEL_UPGRADE_CHANNEL >
// 构建期注入的版本类型（dev 构建默认开发通道，tag 构建默认稳定通道）> 稳定版。
package upgrade

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// 更新通道标识
const (
	// ChannelStable 稳定版通道：只检测正式发布版本
	ChannelStable = `stable`
	// ChannelDev 开发版通道：检测包含预发布版本在内的最新构建
	ChannelDev = `dev`
	// DefaultChannel 默认更新通道
	DefaultChannel = ChannelStable
)

// channelFileName 通道选择文件名（位于配置目录内）
const channelFileName = `upgrade_channel.json`

// errChannelInvalid 无效的更新通道
var errChannelInvalid = errors.New(`无效的更新通道（可选：stable 稳定版 / dev 开发版）`)

// NormalizeChannel 归一化通道名：裁剪空白并转小写；合法通道返回标准标识，非法返回空串
func NormalizeChannel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case ChannelStable:
		return ChannelStable
	case ChannelDev:
		return ChannelDev
	}
	return ``
}

// ChannelLabel 通道的中文标签（未知通道返回空串）
func ChannelLabel(channel string) string {
	switch NormalizeChannel(channel) {
	case ChannelDev:
		return `开发版`
	case ChannelStable:
		return `稳定版`
	}
	return ``
}

// channelStore 更新通道存储（并发安全）
type channelStore struct {
	mu    sync.RWMutex // 读写锁
	dir   string       // 配置目录（空=仅内存不落盘）
	value string       // 当前通道标识（已归一化）
}

// newChannelStore 创建通道存储。
// 初值优先级：构建期注入的版本类型（dev 构建默认跟开发通道）> 环境变量 >
// 稳定版；已持久化的面板内选择在 load() 中覆盖全部默认值。
// dir 为空时仅使用内存（不落盘）。
func newChannelStore(dir, envDefault, buildDefault string) *channelStore {
	store := &channelStore{dir: dir, value: DefaultChannel}
	if channel := NormalizeChannel(buildDefault); strings.Compare(channel, ``) != 0 {
		store.value = channel
	}
	if channel := NormalizeChannel(envDefault); strings.Compare(channel, ``) != 0 {
		store.value = channel
	}
	store.load()
	return store
}

// path 通道选择文件路径
func (s *channelStore) path() string {
	if strings.Compare(s.dir, ``) == 0 {
		return ``
	}
	return filepath.Join(s.dir, channelFileName)
}

// load 读取已持久化的通道选择（文件不存在或内容非法时保留初值，不影响升级检查）
func (s *channelStore) load() {
	file := s.path()
	if strings.Compare(file, ``) == 0 {
		return
	}
	// #nosec G304 -- 通道状态文件名固定，目录来自 upgrade.ConfigDir（面板配置目录）
	raw, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return
	}
	if channel := NormalizeChannel(value); strings.Compare(channel, ``) != 0 {
		s.mu.Lock()
		s.value = channel
		s.mu.Unlock()
	}
}

// get 当前通道标识
func (s *channelStore) get() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

// set 切换并持久化通道（非法通道返回错误）
func (s *channelStore) set(channel string) error {
	normalized := NormalizeChannel(channel)
	if strings.Compare(normalized, ``) == 0 {
		return errChannelInvalid
	}
	s.mu.Lock()
	s.value = normalized
	s.mu.Unlock()
	return s.save()
}

// save 写回通道选择（目录不可写时返回错误，由调用方决定是否提示）
func (s *channelStore) save() error {
	file := s.path()
	if strings.Compare(file, ``) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	raw, err := json.Marshal(s.get())
	if err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o600)
}

// Channel 当前更新通道（stable / dev）
func (s *Service) Channel() string {
	s.init()
	return s.channel.get()
}

// SetChannel 切换并持久化更新通道，返回归一化后的通道标识
func (s *Service) SetChannel(channel string) (string, error) {
	s.init()
	normalized := NormalizeChannel(channel)
	if strings.Compare(normalized, ``) == 0 {
		return ``, errChannelInvalid
	}
	if err := s.channel.set(normalized); err != nil {
		return ``, err
	}
	logger.UpgradeInfo(`更新通道已切换`,
		zap.String(`channel`, normalized),
		zap.String(`label`, ChannelLabel(normalized)))
	return normalized, nil
}
