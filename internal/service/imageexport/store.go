// store.go 镜像导出归档文件的生命周期：创建、只读定稿、过期清理。
package imageexport

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// taskFileRE 只清理本模块生成的文件，避免误删自定义目录里的其它 tar 包。
var taskFileRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\.tar$`)

// Create 创建任务对应的 tar 文件（0600，写入阶段可写）。
// 返回打开的文件与绝对路径；调用方负责关闭，成功后再调 Finalize 收紧权限。
func Create(taskID string) (*os.File, string, error) {
	if !taskFileRE.MatchString(taskID + `.tar`) {
		return nil, ``, fmt.Errorf(`非法任务 ID: %q`, taskID)
	}
	dir := EffectiveDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, ``, fmt.Errorf(`创建镜像保存目录失败: %v`, err)
	}
	path := filepath.Join(dir, taskID+`.tar`)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- 路径由服务端任务 ID 与配置目录拼成
	if err != nil {
		return nil, ``, fmt.Errorf(`创建镜像归档失败: %v`, err)
	}
	return f, path, nil
}

// Finalize 关闭并收紧为只读权限（0400）。下载只需要读，面板不再改写导出包。
func Finalize(f *os.File, path string) error {
	if f == nil {
		return fmt.Errorf(`镜像归档文件句柄为空`)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf(`写入镜像归档失败: %v`, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf(`关闭镜像归档失败: %v`, err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		return fmt.Errorf(`设置镜像归档只读权限失败: %v`, err)
	}
	return nil
}

// Remove 删除导出文件（不存在不算错误）。
func Remove(path string) error {
	if strings.Compare(path, ``) == 0 {
		return nil
	}
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ExpiresAt 文件过期时间；文件不存在返回零值。
func ExpiresAt(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}
	}
	return info.ModTime().Add(Retention())
}

// Contains 判断路径是否为本模块管理的文件（防止下载接口读取任意路径）。
func Contains(path string) bool {
	clean := filepath.Clean(path)
	if !taskFileRE.MatchString(filepath.Base(clean)) {
		return false
	}
	cfg := Get()
	dirs := append([]string{effectiveDir(cfg), DefaultDir()}, cfg.Dirs...)
	for _, dir := range dirs {
		if strings.Compare(filepath.Clean(dir), filepath.Dir(clean)) == 0 {
			return true
		}
	}
	return false
}

// Cleanup 按当前保留策略清理过期镜像归档，返回删除份数。
func Cleanup() int {
	cfg := Get()
	cutoff := time.Now().Add(-time.Duration(cfg.RetentionHours) * time.Hour)
	dirs := append([]string{effectiveDir(cfg), DefaultDir()}, cfg.Dirs...)
	seen := map[string]bool{}
	removed := 0
	for _, dir := range dirs {
		clean := filepath.Clean(dir)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		removed += cleanupDir(clean, cutoff)
	}
	return removed
}

// cleanupDir 只删除本模块命名规则的过期文件。
func cleanupDir(dir string, cutoff time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !taskFileRE.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err == nil {
			removed++
		}
	}
	return removed
}

var cleanerOnce sync.Once

// StartCleaner 启动后台自动清理：启动时先清一次，之后每 10 分钟运行。
// 面板测试环境不调用；常驻 goroutine 与进程同生命周期。
func StartCleaner() {
	cleanerOnce.Do(func() {
		go func() {
			runCleanup()
			ticker := time.NewTicker(cleanupInterval)
			defer ticker.Stop()
			for range ticker.C {
				runCleanup()
			}
		}()
	})
}

func runCleanup() {
	if removed := Cleanup(); removed > 0 {
		logger.Info(`镜像导出归档过期清理`, zap.Int(`removed`, removed))
	}
}
