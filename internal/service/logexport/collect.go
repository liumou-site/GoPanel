// collect.go 日志目录扫描与文件挑选：哪些文件算「运行日志」、挑多少份、按什么顺序。
package logexport

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
)

// mainLogName 主日志文件名（与 logger 包的默认值一致）。
const mainLogName = `gopanel.log`

const (
	dbInitLogName      = `db-init.log`
	upgradeLogName     = `upgrade.log`
	installLogName     = `install.log`
	serviceLogName     = `service.log`
	sshGuardianLogName = `ssh-guardian.log`
)

// describeLog 按文件名给出「作用 + 主要记录内容」，供前端清单与导出包 README 展示。
// 未知文件不猜测业务含义，明确标记为未识别，避免把普通文件误当成面板日志。
func describeLog(name string) string {
	switch name {
	case mainLogName:
		return `主运行日志：记录 HTTP 请求、鉴权、业务操作、后台任务与运行时错误；JSON 行格式，按大小轮转`
	case mainLogName + `.old`:
		return `主日志轮转备份：上一份 gopanel.log，保留最近一次轮转内容`
	case dbInitLogName:
		return `数据库初始化日志：启动自检、数据库连接与逐表迁移明细；每次启动覆盖`
	case upgradeLogName:
		return `升级专用日志：版本检测、资产下载、替换、重启生效与回滚；追加保留历史`
	case installLogName:
		return `安装向导日志：建表、初始化数据与逐步安装进度；追加保留历史`
	case serviceLogName:
		return `系统服务管理日志：服务安装、卸载、启停的每一步与失败原因；追加保留历史`
	case sshGuardianLogName:
		return `SSH 守护日志：监控循环、周期检查、库内备份 / 恢复明细与失败原因；追加保留历史`
	default:
		if strings.HasPrefix(name, mainLogName+`.`) {
			return `主日志轮转备份：历史 gopanel.log 归档，按文件时间区分`
		}
		return `未识别的日志文件：可能是手动放入或其他组件生成，不代表 GoPanel 运行记录`
	}
}

// readmeName 包内说明条目（放根目录，解开就能读懂每个文件是什么）。
const readmeName = `README.txt`

// FileInfo 选中待打包的日志文件。
type FileInfo struct {
	// Name 包内条目名（即日志目录内的文件名）
	Name string `json:"name"`
	// Description 文件作用与主要记录内容（按文件名识别）
	Description string `json:"description"`
	// Path 磁盘上的绝对路径（仅后端使用，不对外展示）
	Path string `json:"-"`
	// Size 文件字节数
	Size int64 `json:"size"`
	// ModTime 最后修改时间（Unix 秒）
	ModTime int64 `json:"mod_time"`
}

// Status 日志目录现状（前端「运行日志」页顶部的只读展示）。
type Status struct {
	Dir       string     `json:"dir"`        // 当前日志目录
	LogFile   string     `json:"log_file"`   // 主日志文件名
	MaxMB     int        `json:"max_mb"`     // 单文件轮转上限（MB）
	Level     string     `json:"level"`      // 终端日志级别
	FileLevel string     `json:"file_level"` // 文件日志级别
	Files     []FileInfo `json:"files"`      // 本次导出会收录的文件
	TotalSize int64      `json:"total_size"` // 收录文件总字节数
	// Excluded 未收录的文件与原因（份数/总量上限、目录不可读等）。
	// Files 与 Excluded 恒为非 nil 切片：编码为 [] 而不是 null，前端拿到就能直接 .length
	Excluded []string `json:"excluded"`
}

// StatusNow 返回日志目录现状（导出接口与页面状态查询共用）。
func StatusNow() *Status {
	st, _, _ := scan()
	return st
}

// scan 扫描日志目录，挑出本次要打包的文件。
//
// 选取规则：
//  1. 主日志 gopanel.log 必取；其余按修改时间倒序补齐历史（轮转备份与
//     db-init / upgrade / install / service / ssh-guardian 等专用日志），
//     最多 maxFiles 份 —— 排查现场几乎总在最近几份里。
//  2. 只取普通文件；符号链接一律跳过（避免经链接读到面板外的敏感文件）。
//  3. 超量时按「后进先出」丢弃更旧的，并在 Excluded 里写明原因。
func scan() (*Status, []FileInfo, []string) {
	dir := logger.Dir()
	st := &Status{
		Dir:       dir,
		LogFile:   mainLogName,
		MaxMB:     logger.FileMaxSizeMB(),
		Level:     logger.Level(),
		FileLevel: logger.FileLevel(),
		Files:     []FileInfo{},
		Excluded:  []string{},
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		st.Excluded = append(st.Excluded, `日志目录不可读: `+err.Error())
		return st, nil, st.Excluded
	}

	candidates := make([]FileInfo, 0, len(entries))
	for _, e := range entries {
		// 符号链接不跟随：日志目录里通过链接指向面板外的情况不应被导出
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		candidates = append(candidates, FileInfo{
			Name:        e.Name(),
			Description: describeLog(e.Name()),
			Path:        filepath.Join(dir, e.Name()),
			Size:        info.Size(),
			ModTime:     info.ModTime().Unix(),
		})
	}
	sortCandidates(candidates)

	excluded := make([]string, 0, len(candidates))
	if len(candidates) > maxFiles {
		for _, f := range candidates[maxFiles:] {
			excluded = append(excluded, `超出份数上限（`+itoa(maxFiles)+` 份）未收录: `+f.Name)
		}
		candidates = candidates[:maxFiles]
	}

	picked := make([]FileInfo, 0, len(candidates))
	var total int64
	for _, f := range candidates {
		if total+f.Size > maxTotalBytes {
			excluded = append(excluded, `超出总量上限（`+itoa(int(maxTotalBytes>>20))+`MB）未收录: `+f.Name)
			continue
		}
		total += f.Size
		picked = append(picked, f)
	}
	st.Files = picked
	st.TotalSize = total
	st.Excluded = append(st.Excluded, excluded...)
	return st, picked, st.Excluded
}

// sortCandidates 主日志排最前，其余按修改时间倒序（同刻按名字倒序，结果稳定）。
func sortCandidates(list []FileInfo) {
	sort.SliceStable(list, func(i, j int) bool {
		li, lj := strings.Compare(list[i].Name, mainLogName) == 0, strings.Compare(list[j].Name, mainLogName) == 0
		if li != lj {
			return li
		}
		if list[i].ModTime != list[j].ModTime {
			return list[i].ModTime > list[j].ModTime
		}
		return list[i].Name > list[j].Name
	})
}

// ArchiveBaseName 导出包文件名（带时间戳，多次导出不互相覆盖）。
func ArchiveBaseName() string { return `gopanel-logs-` + nowStamp() }

// readmeContent 包内说明：让拿到包的运维/开发不必回头问「这些是什么」。
func readmeContent(st *Status) string {
	var b strings.Builder
	b.WriteString("GoPanel 运行日志导出包\n")
	b.WriteString("======================\n\n")
	b.WriteString("日志目录: " + st.Dir + "\n")
	b.WriteString("主日志:   " + st.LogFile + "（JSON 行格式，每行一条记录）\n")
	b.WriteString("轮转策略: 单文件 " + itoa(st.MaxMB) + "MB 后重命名为 <原名>.old（仅保留当前 + 一份备份）\n")
	b.WriteString("日志级别: 终端 " + st.Level + " / 文件 " + st.FileLevel + "\n\n")
	b.WriteString("收录文件:\n")
	for _, f := range st.Files {
		b.WriteString("  - " + f.Name + "（" + humanSize(f.Size) + "）\n")
		if strings.Compare(f.Description, "") != 0 {
			b.WriteString("      " + f.Description + "\n")
		}
	}
	if len(st.Excluded) > 0 {
		b.WriteString("\n未收录:\n")
		for _, e := range st.Excluded {
			b.WriteString("  - " + e + "\n")
		}
	}
	b.WriteString("\n说明:\n")
	b.WriteString("  1. 单文件超过 " + itoa(int(maxFileBytes>>20)) + "MB 时只保留尾部，\n")
	b.WriteString("     条目名以 " + tailMarker + " 结尾，并丢弃被截断的首行。\n")
	b.WriteString("  2. 内容已脱敏：Authorization / X-API-Key / Cookie / 密码类字段替换为 ***。\n")
	b.WriteString("  3. 排查建议：先用出错响应里的 request_id 在日志中定位同一请求的全部记录。\n")
	return b.String()
}
