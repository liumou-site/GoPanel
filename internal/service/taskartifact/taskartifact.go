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

// RemovePath 按绝对路径删除产物（友好命名产物用；不存在不算错误）。
// 路径必须在本模块产物目录内，防止误删任意文件。
func RemovePath(path string) error {
	if !Contains(path) {
		return fmt.Errorf(`产物路径不受管理: %q`, path)
	}
	err := os.Remove(path)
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

// friendlyRE 友好命名产物的磁盘名：_<任务ID>__<安全化文件名>_。
// 任务 ID 是 UUID（含连字符），文件名经 sanitize 白名单清洗。
var friendlyRE = regexp.MustCompile(`^[0-9a-fA-F-]{36}__[A-Za-z0-9_.\-]{1,200}$`)

// CreateFriendly 在产物目录创建以友好文件名命名的空产物文件（0600），
// 磁盘名为 _<任务ID>__<文件名>_，下载时由 DownloadName 剥掉前缀还原为
// 用户可读的名字（如 gopanel-demo-1.0.0-amd64-offline.tar.gz）。
// 产物内容通常由外部命令（tar）或文件搬移写入，调用方写完后调 FinalizePath 收尾。
func CreateFriendly(id, fileName string) (string, error) {
	name := id + `__` + sanitize(fileName)
	if !friendlyRE.MatchString(name) {
		return ``, fmt.Errorf(`非法产物文件名: %q`, fileName)
	}
	if err := os.MkdirAll(dir(), 0o750); err != nil {
		return ``, fmt.Errorf(`创建任务产物目录失败: %v`, err)
	}
	path := filepath.Join(dir(), name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- 路径由服务端任务 ID 与清洗后的文件名拼成
	if err != nil {
		return ``, fmt.Errorf(`创建任务产物文件失败: %v`, err)
	}
	if err := f.Close(); err != nil {
		return ``, fmt.Errorf(`创建任务产物文件失败: %v`, err)
	}
	return path, nil
}

// FinalizePath 产物写入完成后的收尾：收紧为只读（0400）。
// 与 Finalize 的差别：产物由外部命令或文件搬移生成，没有打开的句柄可 Sync。
func FinalizePath(path string) error {
	if !Contains(path) {
		return fmt.Errorf(`产物路径不受管理: %q`, path)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		return fmt.Errorf(`设置产物只读权限失败: %v`, err)
	}
	return nil
}

// artifactBaseRE 产物磁盘名的白名单：任务 ID（UUID）开头，后跟 _ 或 __，
// 再接类型名（Path 命名）或友好文件名（CreateFriendly 命名）。
var artifactBaseRE = regexp.MustCompile(`^[0-9a-fA-F-]{36}_{1,2}[A-Za-z0-9_.\-]{1,200}$`)

// Contains 判断路径是否为本模块管理的产物文件（防止下载接口读取任意路径）。
func Contains(path string) bool {
	clean := filepath.Clean(path)
	if !artifactBaseRE.MatchString(filepath.Base(clean)) {
		return false
	}
	// #nosec G304 -- clean 来自服务端任务记录，且要求与本模块产物目录完全一致
	return strings.EqualFold(filepath.Dir(clean), dirAbs())
}

// DownloadName 产物下载时的文件名：友好命名剥掉 _<任务ID>__ 前缀，
// 其余命名（<任务ID>_<类型>.<后缀>）直接用磁盘名。
func DownloadName(path string) string {
	base := filepath.Base(filepath.Clean(path))
	if idx := strings.Index(base, `__`); idx > 0 && friendlyRE.MatchString(base) {
		return base[idx+2:]
	}
	return base
}

// dirAbs 产物目录的绝对路径（Contains 比较用）。
func dirAbs() string {
	abs, err := filepath.Abs(dir())
	if err != nil {
		return dir()
	}
	return abs
}
