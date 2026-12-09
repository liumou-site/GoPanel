// Package imageexport 镜像导出归档的保存配置：自定义目录、默认目录与保留时长。
//
// 导出文件由后台任务生成，默认保存在工作目录 data/image-export 下，保留 24 小时；
// 管理员可在「系统设置 → 镜像导出」改为绝对路径。配置落 nging_kv，重启后仍生效。
package imageexport

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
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
	// MaxRetentionHours 自定义保留时长上限（30 天）。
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

// View 前端设置页使用的生效视图。
type View struct {
	Dir                    string `json:"dir"`
	DefaultDir             string `json:"default_dir"`
	EffectiveDir           string `json:"effective_dir"`
	RetentionHours         int    `json:"retention_hours"`
	ReadOnly               bool   `json:"read_only"`
	CleanupIntervalMinutes int    `json:"cleanup_interval_minutes"`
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

// ViewOf 构造设置页视图。
func ViewOf() View {
	cfg := Get()
	return View{
		Dir:                    cfg.Dir,
		DefaultDir:             DefaultDir(),
		EffectiveDir:           effectiveDir(cfg),
		RetentionHours:         cfg.RetentionHours,
		ReadOnly:               true,
		CleanupIntervalMinutes: int(cleanupInterval / time.Minute),
	}
}

// Save 保存目录与保留时长；dir 为空表示恢复默认目录。
// 目录必须为绝对路径且可写，服务端会在保存时创建并做一次写探针。
func Save(dir string, retentionHours int) (View, error) {
	if retentionHours <= 0 {
		retentionHours = DefaultRetentionHours
	}
	if retentionHours > MaxRetentionHours {
		return View{}, fmt.Errorf(`保留时长不能超过 %d 小时`, MaxRetentionHours)
	}
	dir, err := validateDir(dir)
	if err != nil {
		return View{}, err
	}
	old := Get()
	cfg := Config{
		Dir:            dir,
		RetentionHours: retentionHours,
		Dirs:           cleanDirs(old.Dirs),
	}
	cfg.Dirs = appendDir(cfg.Dirs, effectiveDir(old))
	cfg.Dirs = appendDir(cfg.Dirs, DefaultDir())
	cfg.Dirs = appendDir(cfg.Dirs, effectiveDir(cfg))
	raw, err := json.Marshal(cfg)
	if err != nil {
		return View{}, err
	}
	if err := kvrepo.New().SetValue(kvType, kvKey, string(raw), `json`); err != nil {
		return View{}, err
	}
	cacheMu.Lock()
	cached = &cfg
	loaded = true
	cacheMu.Unlock()
	return ViewOf(), nil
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

// validateDir 校验自定义目录：绝对路径、存在且为目录、可写。
func validateDir(dir string) (string, error) {
	d := strings.TrimSpace(dir)
	if strings.Compare(d, ``) == 0 {
		return ``, nil
	}
	if !filepath.IsAbs(d) {
		return ``, errors.New(`保存路径必须为绝对路径，例如 /data/gopanel-images`)
	}
	d = filepath.Clean(d)
	if strings.Compare(d, string(filepath.Separator)) == 0 {
		return ``, errors.New(`不能把镜像保存到根目录`)
	}
	if err := os.MkdirAll(d, 0o750); err != nil {
		return ``, fmt.Errorf(`创建保存目录失败: %v`, err)
	}
	info, err := os.Stat(d)
	if err != nil {
		return ``, fmt.Errorf(`检查保存目录失败: %v`, err)
	}
	if !info.IsDir() {
		return ``, errors.New(`保存路径不是目录`)
	}
	f, err := os.CreateTemp(d, `.gopanel-write-*`)
	if err != nil {
		return ``, fmt.Errorf(`目录不可写: %v`, err)
	}
	probe := f.Name()
	_ = f.Close()
	_ = os.Remove(probe)
	return d, nil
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
