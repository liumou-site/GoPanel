// journal_files.go 传统 syslog / 服务日志的体积体检。
//
// 为什么和 journald 分开：journald 是「一个目录 + 一份配置」，syslog 是「一堆
// 各自独立的文件 + logrotate」——出问题的证据完全不同（前者看 SystemMaxUse，
// 后者看 logrotate 是否还在跑），混在一个文件里读起来会两件事互相打断。
// 判定口径一致：测不到就不说话，拿 0 字节当「没问题」比漏报更误导。
package systemcheck

import (
	"fmt"
)

// journalFile 一个待测的传统日志文件及其说明。
type journalFile struct {
	Path  string
	Label string // 展示名（nginx / mysql 带服务名才看得懂）
	Hint  string // 失控时该往哪儿查
}

// journalLogFiles 传统 syslog / 服务日志的体检清单。
var journalLogFiles = []journalFile{
	{Path: `/var/log/syslog`, Label: `syslog`, Hint: `journald 或 rsyslog 在写，可用 logrotate 限制大小`},
	{Path: `/var/log/messages`, Label: `messages`, Hint: `rsyslog 主日志，检查 /etc/logrotate.d/rsyslog`},
	{Path: `/var/log/daemon.log`, Label: `daemon.log`, Hint: `守护进程日志，检查 rsyslog 是否缺轮转规则`},
	{Path: `/var/log/kern.log`, Label: `kern.log`, Hint: `内核日志，常见原因是内核反复报错（网卡 / 磁盘）`},
	{Path: `/var/log/auth.log`, Label: `auth.log`, Hint: `认证日志，异常增长多为暴力破解尝试`},
	{Path: `/var/log/nginx/error.log`, Label: `nginx error.log`, Hint: `nginx 报错循环，先修错误本身再清日志`},
	{Path: `/var/log/mysql/error.log`, Label: `mysql error.log`, Hint: `MySQL 反复报错，先看报错内容再清日志`},
}

// logFileItems 传统日志文件体积体检（不存在或读不到的文件直接跳过）。
func logFileItems(p *probe) []*Item {
	items := make([]*Item, 0, 4)
	oversized := 0
	for _, file := range journalLogFiles {
		size, ok := fileSize(p, file.Path)
		if !ok || size <= LogFileWarnBytes {
			continue // 不存在的文件不产出任何项，否则整页都是「日志正常」的噪音
		}
		oversized++
		items = append(items, logItem(logItemParams{
			Level: LevelWarning,
			Title: fmt.Sprintf(`%s 已达 %s`, file.Label, humanBytes(size)),
			Detail: fmt.Sprintf(`%s 体积 %s，超过 %s 提醒线；%s`,
				file.Path, humanBytes(size), humanBytes(LogFileWarnBytes), file.Hint),
			Target: file.Path,
			Advice: fmt.Sprintf(`truncate -s 0 %s 立即回收空间，并检查 logrotate 是否在跑：logrotate -d /etc/logrotate.conf`, file.Path),
		}))
	}
	if item := logrotateItem(p, oversized); item != nil {
		items = append(items, item)
	}
	return items
}

// logrotateItem /etc/logrotate.d 缺失或不可读时的判定。
//
// 只有确实存在超大日志（已超过 1 GiB）才提醒：没有 logrotate 但日志都很小，
// 说明要么有别的轮转机制（容器 / 应用自管），要么写日志本来就少。
func logrotateItem(p *probe, oversized int) *Item {
	if _, err := p.ReadDir(logrotateConfDir); err == nil || oversized == 0 {
		return nil
	}
	return logItem(logItemParams{
		Level: LevelWarning,
		Title: `未配置日志轮转`,
		Detail: fmt.Sprintf(`%s 不可读或不存在，同时已发现 %d 个超过 %s 的日志文件，日志会持续增长直到写满分区`,
			logrotateConfDir, oversized, humanBytes(LogFileWarnBytes)),
		Target: logrotateConfDir,
		Advice: `安装并配置 logrotate（在 /etc/logrotate.d/<服务> 指定 size/daily 与 rotate 份数），` +
			`或改用 systemd-journald 的 SystemMaxUse 统一限制`,
	})
}
