// Package taskartifact 后台任务的产物文件：长耗时任务把结果（如全量备份 ZIP）
// 写到工作目录 data/task-artifact/，任务结束由前端凭任务 ID 下载。
//
// 为什么不让任务把结果塞进任务行 / 通知里：备份包动辄几百 MB，塞进数据库
// 或 HTTP 响应体都不可能；产物落文件 + 单独下载接口是唯一能撑住大包的做法。
//
// 命名沿用任务日志的约定：<任务ID>_<类型>.<后缀>，
// 与任务中心一一对应，人也能在目录里直接找到「哪个任务产出了什么」。
package taskartifact

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DirName 产物目录（相对进程工作目录）
const DirName = `data/task-artifact`

// MaxAge 产物保留时长：超过后由启动清理回收（产物是「一次性下载物」，
// 不像任务日志需要长期追溯）
const MaxAge = 24 * time.Hour

// safeRE 文件名片段白名单（任务 ID 与后缀都来自服务端，这里仍做过滤）
var safeRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// dir 产物目录（每次解析，便于测试切换）
var (
	mu      sync.Mutex
	baseDir string // 目录覆盖值（测试用；空 = 工作目录下 DirName）
)

// SetDir 覆盖产物目录（空串恢复默认；测试与非常规部署用）
func SetDir(d string) {
	mu.Lock()
	baseDir = strings.TrimSpace(d)
	mu.Unlock()
}

// dir 产物目录（相对工作目录；测试可经 SetDir 覆盖）
func dir() string {
	mu.Lock()
	defer mu.Unlock()
	if strings.Compare(baseDir, ``) != 0 {
		return baseDir
	}
	return DirName
}

// Path 产物文件路径：<任务ID>_<类型>.<后缀>。
// 后缀不含点（如 zip / task-yaml），非法字符一律替换，保证是单层文件名。
func Path(id, typ, ext string) string {
	return filepath.Join(dir(), fileName(id, typ, ext))
}

func fileName(id, typ, ext string) string {
	return sanitize(id) + `_` + sanitize(typ) + `.` + sanitize(ext)
}

// sanitize 把任意字符串压成 [A-Za-z0-9_.-] 片段，并丢掉路径分隔符与上跳
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), `_.-`)
	if strings.Compare(out, ``) == 0 {
		return `task`
	}
	return out
}

// Create 在产物目录内创建文件（自动建目录），调用方负责写入与关闭。
func Create(id, typ, ext string) (*os.File, error) {
	if !safeRE.MatchString(sanitize(ext)) {
		return nil, fmt.Errorf(`非法产物后缀: %q`, ext)
	}
	if err := os.MkdirAll(dir(), 0o750); err != nil {
		return nil, fmt.Errorf(`创建任务产物目录失败: %v`, err)
	}
	return os.OpenFile(Path(id, typ, ext), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
}

// Exists 产物是否已生成（下载接口据此判断 404 还是流式返回）
func Exists(id, typ, ext string) bool {
	info, err := os.Stat(Path(id, typ, ext))
	return err == nil && info != nil && info.Mode().IsRegular()
}

// Remove 删除产物（不存在不算错误）
func Remove(id, typ, ext string) error {
	err := os.Remove(Path(id, typ, ext))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Cleanup 回收过期产物，返回删除份数。启动时调用一次即可 ——
// 产物不被长期依赖，没有理由为它常驻一个定时器。
func Cleanup() int {
	entries, err := os.ReadDir(dir())
	if err != nil {
		return 0
	}
	deadline := time.Now().Add(-MaxAge)
	removed := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(deadline) {
			continue
		}
		if err := os.Remove(filepath.Join(dir(), e.Name())); err == nil {
			removed++
		}
	}
	return removed
}
