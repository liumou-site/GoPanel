// Package crontab 系统定时任务（cron）管理。
//
// 管理范围：
//   - 用户 crontab：/var/spool/cron/crontabs/<user>（Debian 系）或
//     /var/spool/cron/<user>（RHEL 系）；
//   - 系统定时任务：/etc/crontab 与 /etc/cron.d/*。
//
// 读写直接操作 crontab 文件（原子写 + 权限/属主修正），cron 守护进程经
// inotify 自动感知变更，无需重启服务；「禁用 = 行首注释、启用 = 去注释」，
// 与面板其他模块（SSH 公钥等）的注释约定一致。
//
// 部署形态：二进制宿主机安装，面板直接操作本机 crontab 文件。
package crontab

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
)

// 错误哨兵
var (
	// ErrUnavailable 当前环境不支持
	ErrUnavailable = errors.New(`当前环境不支持定时任务管理`)
	// ErrInvalidInput 参数不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrNotFound 目标任务不存在
	ErrNotFound = errors.New(`任务不存在`)
)

// 源文件类型
const (
	SourceTypeUser   = `user`   // 用户 crontab（行内无 user 字段）
	SourceTypeSystem = `system` // /etc/crontab（行内含 user 字段）
	SourceTypeCronD  = `cron_d` // /etc/cron.d/*（行内含 user 字段）
)

// spoolCandidates 用户 crontab 目录候选（Debian 系 / RHEL 系）
var spoolCandidates = []string{`/var/spool/cron/crontabs`, `/var/spool/cron`}

// Available 当前环境是否支持（二进制宿主机安装：始终可用）
func Available() bool {
	return true
}

// CronSource 可管理的 crontab 来源文件。
type CronSource struct {
	Path   string `json:"path"`   // 文件绝对路径
	Type   string `json:"type"`   // user / system / cron_d
	User   string `json:"user"`   // user 型来源的属主用户（其余为空）
	Exists bool   `json:"exists"` // 文件当前是否存在
}

// CronJob 单条定时任务。
type CronJob struct {
	ID       string `json:"id"`       // 稳定标识（文件:行号:内容摘要，操作时校验防串行）
	Source   string `json:"source"`   // 所在文件路径
	Type     string `json:"type"`     // user / system / cron_d
	User     string `json:"user"`     // 执行用户（user 型来源取文件属主）
	Schedule string `json:"schedule"` // 调度表达式（5 段或 @ 形式）
	Command  string `json:"command"`  // 执行命令
	Remark   string `json:"remark"`   // 备注（紧邻任务行上方的注释行）
	Enabled  bool   `json:"enabled"`  // 是否启用（禁用 = 行首注释）
	Line     int    `json:"line"`     // 所在行号（从 1 开始）
}

// CronListResult 定时任务列表结果。
type CronListResult struct {
	Available bool          `json:"available"` // 当前环境是否支持
	Jobs      []*CronJob    `json:"jobs"`      // 全部任务（按来源文件分组排序）
	Sources   []*CronSource `json:"sources"`   // 可管理的来源文件
	Total     int           `json:"total"`     // 任务数量
}

// jobID 生成任务标识（来源路径 + 行号+内容摘要的短哈希；
// 操作时按当前文件重算比对，文件被外部改动导致错位时匹配失败要求刷新）
func jobID(source string, line int, content string) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(line) + "|" + content))
	return source + ":" + hex.EncodeToString(sum[:4])
}
