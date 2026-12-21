// Package imageexport 镜像导出归档的保存配置：保存目录与保留时长。
//
// 导出文件由容器管理的后台任务生成，默认保存在工作目录 data/image-export 下，保留 24 小时。
// 自定义目录与保留时长持久化在 kv 仓储（gopanel_kv 表，type=container/key=image_export）。
package imageexport

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"

	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
)

const (
	// DefaultDirName 默认镜像导出目录（相对面板工作目录）。
	DefaultDirName = `data/image-export`
	// DefaultRetentionHours 默认保留时长（小时）。
	DefaultRetentionHours = 24
	// MaxRetentionHours 保留时长上限（30 天），用于校正历史配置。
	MaxRetentionHours = 720
	// cleanupInterval 自动清理周期。
	cleanupInterval = 10 * time.Minute
	kvType          = `container`
	kvKey           = `image_export`
)

// Config 持久化配置；Dir 为空表示使用默认目录。
type Config struct {
	Dir            string   `json:"dir"`
	RetentionHours int      `json:"retention_hours"`
	Dirs           []string `json:"dirs,omitempty"`
}

var (
	cacheMu sync.RWMutex
	cached  *Config
	loaded  bool
)

// DefaultDir 默认目录的绝对路径。
func DefaultDir() string {
	abs, err := filepath.Abs(DefaultDirName)
	if err != nil {
		return DefaultDirName
	}
	return abs
}

// EffectiveDir 当前生效目录（自定义优先，否则默认）。
func EffectiveDir() string {
	return effectiveDir(Get())
}

func effectiveDir(cfg Config) string {
	if d := strings.TrimSpace(cfg.Dir); strings.Compare(d, ``) != 0 {
		return d
	}
	return DefaultDir()
}

// Retention 当前保留时长。
func Retention() time.Duration {
	return time.Duration(Get().RetentionHours) * time.Hour
}

// Get 读取持久化配置；数据库未就绪或记录损坏时回退默认值。
func Get() Config {
	cacheMu.RLock()
	if loaded && cached != nil {
		cfg := *cached
		cacheMu.RUnlock()
		return cfg
	}
	cacheMu.RUnlock()

	cacheMu.Lock()
	defer cacheMu.Unlock()
	if loaded && cached != nil {
		return *cached
	}
	cfg := Config{RetentionHours: DefaultRetentionHours}
	if raw, ok, err := kvrepo.New().GetValue(kvType, kvKey); err == nil && ok {
		var stored Config
		if json.Unmarshal([]byte(raw), &stored) == nil {
			cfg.Dir = strings.TrimSpace(stored.Dir)
			cfg.RetentionHours = normalizeRetention(stored.RetentionHours)
			cfg.Dirs = cleanDirs(stored.Dirs)
		}
	}
	cached = &cfg
	loaded = true
	return cfg
}

// normalizeRetention 把非法值回退到默认；历史记录不因坏值失去清理能力。
func normalizeRetention(v int) int {
	if v <= 0 {
		return DefaultRetentionHours
	}
	if v > MaxRetentionHours {
		return MaxRetentionHours
	}
	return v
}

// cleanDirs 去空、去重并清理路径。
func cleanDirs(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = appendDir(out, d)
	}
	return out
}

func appendDir(dirs []string, dir string) []string {
	d := strings.TrimSpace(dir)
	if strings.Compare(d, ``) == 0 {
		return dirs
	}
	d = filepath.Clean(d)
	for _, old := range dirs {
		if strings.Compare(old, d) == 0 {
			return dirs
		}
	}
	return append(dirs, d)
}
