// Package tasklog 后台任务日志文件：每个任务一份可随时查看的实时日志文件。
//
// 落点与命名（工作目录 data/task-log/）：
//
//	<任务ID>_<类型>.task      例如 3f2b…-…_docker.task
//
// 任务 ID 在前保证唯一与可检索，类型后缀（app / docker / upgrade …）让人
// 在目录里一眼看出这条日志属于哪个业务域。文件是**追加**写入的原始日志，
// 前端读取该文件即可实时渲染进度 —— 拉取超大镜像时无需等任务结束。
//
// 三个约束：
//  1. 命名安全：任务 ID 与类型都来自服务端生成 / 固定常量，这里仍做白名单
//     过滤，杜绝任何路径穿越（`.task` 文件不允许被写成别处的路径）；
//  2. 轮转：目录内最多保留 MaxFiles 份日志，超出的按修改时间删最旧的一份
//     （默认 200，配置项 [task].max_log_files 可改）；
//  3. 缺失即空：日志文件被清理 / 未创建时读取返回空串而非报错，
//     「任务在跑但日志还没落盘」不该让前端报错。
package tasklog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DirName 任务日志目录（相对进程工作目录，与 data/ 其它数据同处一地）
const DirName = `data/task-log`

// FileSuffix 任务日志文件后缀
const FileSuffix = `.task`

// DefaultMaxFiles 默认保留的任务日志份数（配置项 [task].max_log_files 可改）
const DefaultMaxFiles = 200

// taskIDRE 任务 ID 白名单：十六进制 UUID（含连字符），服务端唯一生成源
var taskIDRE = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// typeRE 任务类型白名单：小写字母 / 数字 / 下划线（taskdata.Type* 的取值形态）
var typeRE = regexp.MustCompile(`^[a-z0-9_]{1,30}$`)

// readLimitBytes 单次读取上限（防御性：超大日志不整份读进内存）
const readLimitBytes = 2 << 20

var (
	mu       sync.Mutex
	baseDir  string // 日志目录覆盖值（测试用；空 = 工作目录下 DirName）
	maxFiles = DefaultMaxFiles
)

// SetDir 覆盖日志目录（空串恢复默认；测试与非常规部署用）
func SetDir(dir string) {
	mu.Lock()
	baseDir = strings.TrimSpace(dir)
	mu.Unlock()
}

// SetMaxFiles 设置目录内保留的日志份数上限（<=0 忽略）。超出的按修改时间删最旧。
func SetMaxFiles(n int) {
	if n <= 0 {
		return
	}
	mu.Lock()
	maxFiles = n
	mu.Unlock()
}

// MaxFiles 当前保留份数上限
func MaxFiles() int {
	mu.Lock()
	defer mu.Unlock()
	return maxFiles
}

// dir 日志目录绝对路径（每次解析，避免测试切换工作目录后拿到旧值）
func dir() string {
	mu.Lock()
	override := baseDir
	mu.Unlock()
	if strings.Compare(override, ``) != 0 {
		return override
	}
	return DirName
}

// FileName 任务日志文件名：<任务ID>_<类型>.task。
// 非法字符（理论上不会出现：ID 由 uuid 生成、类型取自常量）被替换为 `_`，
// 保证返回的一定是单层文件名而不是路径。
func FileName(id, typ string) string {
	safeID := id
	if !taskIDRE.MatchString(safeID) {
		safeID = sanitize(safeID)
	}
	safeType := typ
	if !typeRE.MatchString(safeType) {
		safeType = sanitize(strings.ToLower(safeType))
	}
	if strings.Compare(safeID, ``) == 0 {
		safeID = `unknown`
	}
	if strings.Compare(safeType, ``) == 0 {
		safeType = `task`
	}
	return safeID + `_` + safeType + FileSuffix
}

// sanitize 把任意字符串压成 [A-Za-z0-9_] 片段（路径分隔符 / 点 / 空格等一律降级）
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-':
			b.WriteRune('-')
		default:
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), `_`)
}

// Path 任务日志文件完整路径
func Path(id, typ string) string {
	return filepath.Join(dir(), FileName(id, typ))
}

// Write 追加写入任务日志（自动建目录；返回写入字节数）。
// 目录不可写等场景返回错误，调用方应降级为「仅任务行内日志」，不阻断任务。
func Write(id, typ, content string) (int, error) {
	if strings.Compare(content, ``) == 0 {
		return 0, nil
	}
	d := dir()
	if err := os.MkdirAll(d, 0o750); err != nil {
		return 0, fmt.Errorf(`创建任务日志目录失败: %v`, err)
	}
	// #nosec G304 -- 路径由 FileName 白名单过滤后拼接（见 FileName 注释）
	f, err := os.OpenFile(Path(id, typ), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	n, err := f.WriteString(content)
	if err != nil {
		return n, err
	}
	if !strings.HasSuffix(content, "\n") {
		_, _ = f.WriteString("\n")
	}
	return n, nil
}

// Read 读取任务日志（文件不存在返回空串，不报错）。
//
// limit <= 0 表示「默认上限」：只取文件**末尾** readLimitBytes 字节 ——
// 实时进度看的是最新几屏，没必要把上 GB 的历史全读进内存。
// limit > 0 时按该字节数截取末尾（用于分页 / 首屏只取尾部）。
//
// ⚠️ 必须 io.ReadAll 而非单次 f.Read：单次 Read 允许短读（返回的字节数
// 少于缓冲区），大文件会只拿到一小段就当作全文返回。
func Read(id, typ string, limit int) string {
	if limit <= 0 {
		limit = readLimitBytes
	}
	path := Path(id, typ)
	// #nosec G304 -- 路径由 FileName 白名单过滤后拼接（见 FileName 注释）
	f, err := os.Open(path)
	if err != nil {
		return ``
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return ``
	}
	size := info.Size()
	if size > int64(limit) {
		// 从末尾往前取：截断点会落在行中间，读取端再丢一次多字节残片
		if _, err := f.Seek(size-int64(limit), io.SeekStart); err != nil {
			return ``
		}
		size = int64(limit)
	}
	buf, err := io.ReadAll(io.LimitReader(f, size))
	if err != nil {
		return ``
	}
	return string(buf)
}

// Size 任务日志文件当前大小（不存在返回 0）。
func Size(id, typ string) int64 {
	info, err := os.Stat(Path(id, typ))
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

// Remove 删除任务日志文件（任务记录被删除时一并清理；不存在不算错误）
func Remove(id, typ string) error {
	err := os.Remove(Path(id, typ))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Rotate 轮转：目录内日志文件数超过上限时，按修改时间从旧到新删除多余份数。
// 返回本次删除的份数；目录不存在（还没写过日志）直接返回 0。
func Rotate() int {
	mu.Lock()
	limit := maxFiles
	mu.Unlock()
	d := dir()
	entries, err := os.ReadDir(d)
	if err != nil {
		return 0
	}
	type entry struct {
		path string
		mod  time.Time
	}
	files := make([]entry, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), FileSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, entry{path: filepath.Join(d, e.Name()), mod: info.ModTime()})
	}
	if len(files) <= limit {
		return 0
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].mod.Equal(files[j].mod) {
			return files[i].path < files[j].path // 同秒创建时名字序兜底，保证结果稳定
		}
		return files[i].mod.Before(files[j].mod)
	})
	removed := 0
	for _, f := range files[:len(files)-limit] {
		if err := os.Remove(f.path); err != nil {
			continue
		}
		removed++
	}
	return removed
}

// Count 目录内任务日志份数（自检 / 测试用）
func Count() int {
	entries, err := os.ReadDir(dir())
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), FileSuffix) {
			n++
		}
	}
	return n
}
