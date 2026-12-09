package sshmanager

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// 日志文件读取上限（尾部读取，避免整份读取超大日志）
const maxLogReadSize = 8 << 20 // 8MB

// authLogPath 一个候选认证日志文件
type authLogPath struct {
	Path   string // 日志文件绝对路径
	Source string // 来源标记：auth / secure / wtmp
}

// regexp 说明：
//   - 兼容 syslog（Sep 12 10:00:00 host sshd[123]: ...）与 journald
//     （2026-09-12T10:00:00.000000+08:00 host sshd[123]: ...）两种时间前缀；
//   - 只匹配 sshd 相关事件行。
var (
	logPrefixRE = regexp.MustCompile(`^(.*?)sshd\[(\d+)\]:\s*(.*)$`)
	// logTimeRE 从行首提取时间戳（syslog「Sep 12 10:00:01」或 ISO8601/journald 风格）
	logTimeRE    = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?|[A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})`)
	evtFailedRE  = regexp.MustCompile(`^Failed (\S+) for (?:invalid user )?(\S+) from (\S+) port (\d+)`)
	evtAcceptRE  = regexp.MustCompile(`^Accepted (\S+) for (\S+) from (\S+) port (\d+)`)
	evtInvalidRE = regexp.MustCompile(`^Invalid user (\S+) from (\S+)`)
)

// parseAuthLog 解析认证日志内容为登录记录
func parseAuthLog(source, content string) []*sshdata.LoginRecord {
	var out []*sshdata.LoginRecord
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.Compare(line, ``) == 0 || !strings.Contains(line, `sshd[`) {
			continue
		}
		m := logPrefixRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ts := int64(0)
		if tm := logTimeRE.FindStringSubmatch(m[1]); tm != nil {
			ts = parseLogTime(tm[1])
		}
		pid := m[2]
		msg := strings.TrimSpace(m[3])
		rec := &sshdata.LoginRecord{
			Time:     ts,
			TimeText: formatTime(ts),
			PID:      pid,
			Source:   source,
			Raw:      line,
		}
		switch {
		case strings.HasPrefix(msg, `Failed `):
			sub := evtFailedRE.FindStringSubmatch(msg)
			if sub == nil {
				continue
			}
			rec.Method = normalizeMethod(sub[1])
			rec.User = sub[2]
			rec.IP = normalizeIP(sub[3])
			rec.Port = sub[4]
			rec.Success = false
		case strings.HasPrefix(msg, `Accepted `):
			sub := evtAcceptRE.FindStringSubmatch(msg)
			if sub == nil {
				continue
			}
			rec.Method = normalizeMethod(sub[1])
			rec.User = sub[2]
			rec.IP = normalizeIP(sub[3])
			rec.Port = sub[4]
			rec.Success = true
		case strings.HasPrefix(msg, `Invalid user `), strings.HasPrefix(msg, `Invalid user:`):
			sub := evtInvalidRE.FindStringSubmatch(msg)
			if sub == nil {
				continue
			}
			rec.User = sub[1]
			rec.IP = normalizeIP(sub[2])
			rec.Success = false
			rec.Method = `invalid`
		default:
			// 支持 `Connection closed by ...` 之类的其余事件暂不纳入统计
			continue
		}
		out = append(out, rec)
	}
	return out
}

// normalizeMethod 归一化认证方式名称
func normalizeMethod(m string) string {
	switch strings.ToLower(m) {
	case `password`:
		return `password`
	case `publickey`:
		return `publickey`
	case `keyboard-interactive`:
		return `keyboard-interactive`
	}
	return strings.ToLower(m)
}

// normalizeIP 归一化来源地址（去掉 IPv6 映射前缀）
func normalizeIP(ip string) string {
	ip = strings.TrimSpace(ip)
	ip = strings.TrimPrefix(ip, `::ffff:`)
	return ip
}

// parseLogTime 解析日志时间前缀（兼容 syslog 与 ISO8601）
func parseLogTime(prefix string) int64 {
	prefix = strings.TrimSpace(prefix)
	if strings.Compare(prefix, ``) == 0 {
		return 0
	}
	// syslog：Sep 12 10:00:00 / Sep  2 10:00:00（缺年份，按「不晚于当前时间」推断年份）
	for _, layout := range []string{`Jan _2 15:04:05`, `Jan 2 15:04:05`} {
		t, err := time.ParseInLocation(layout, prefix, time.Local)
		if err != nil {
			continue
		}
		now := time.Now()
		t = time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
		if t.After(now.Add(24 * time.Hour)) {
			t = t.AddDate(-1, 0, 0)
		}
		return t.Unix()
	}
	// journald：2026-09-12T10:00:00.000000+08:00
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, `2006-01-02T15:04:05.000000-07:00`} {
		if t, err := time.Parse(layout, prefix); err == nil {
			return t.Unix()
		}
	}
	// 仅日期时间、无时区
	for _, layout := range []string{`2006-01-02 15:04:05`, `2006-01-02T15:04:05`} {
		if t, err := time.ParseInLocation(layout, prefix, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// formatTime Unix 秒 → 本地时间文本
func formatTime(ts int64) string {
	if ts <= 0 {
		return ``
	}
	return time.Unix(ts, 0).Local().Format(`2006-01-02 15:04:05`)
}

// utmpRecord Linux wtmp/utmp 记录中的 ut_type 取值
const (
	utTypeUserProcess = 0x07 // 登录会话
	utTypeDeadProcess = 0x08 // 会话结束
)

// wtmpRecordSize Linux x86_64 上 struct utmp 为 384 字节
const wtmpRecordSize = 384

// parseWtmp 解析二进制 wtmp（仅取登录会话记录），来源标记为 wtmp。
// 字段布局（glibc x86_64）：
//
//	0..3   ut_type(int32)
//	4..7   ut_pid(int32)
//	8..39  ut_line[32]
//	40..43 ut_id[4]
//	44..47 ut_user[32]
//	48..75 ut_host[256]
//	76..    ut_exit(4) + ut_session(4) + ut_tv(8: sec,usec) + ...
func parseWtmp(content []byte) []*sshdata.LoginRecord {
	var out []*sshdata.LoginRecord
	for off := 0; off+wtmpRecordSize <= len(content); off += wtmpRecordSize {
		rec := content[off : off+wtmpRecordSize]
		utType := util.ToInt32FromUint32(binary.LittleEndian.Uint32(rec[0:4]))
		if utType != utTypeUserProcess && utType != utTypeDeadProcess {
			continue
		}
		pid := util.ToInt32FromUint32(binary.LittleEndian.Uint32(rec[4:8]))
		tty := cString(rec[8:40])
		user := cString(rec[44:76])
		host := cString(rec[76:332])
		sec := util.ToInt32FromUint32(binary.LittleEndian.Uint32(rec[340:344]))
		if strings.Compare(user, ``) == 0 {
			continue
		}
		ts := int64(sec)
		if ts <= 0 {
			ts = 0
		}
		out = append(out, &sshdata.LoginRecord{
			Time:      ts,
			TimeText:  formatTime(ts),
			User:      user,
			IP:        normalizeIP(host),
			Method:    `session`,
			Success:   utType == utTypeUserProcess,
			PID:       strconv.Itoa(int(pid)),
			TTY:       tty,
			Hostname:  host,
			SessionID: fmt.Sprintf(`wtmp:%d`, off/wtmpRecordSize),
			Source:    `wtmp`,
			Raw:       fmt.Sprintf(`ut_type=%d ut_pid=%d ut_user=%s ut_line=%s ut_host=%s`, utType, pid, user, tty, host),
		})
	}
	return out
}

// cString 读取固定宽度 C 字符串（以 NUL 截断）
func cString(b []byte) string {
	if i := indexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return strings.TrimSpace(string(b))
}

// indexByte 查找字节位置（标准库 bytes.IndexByte 的轻量替代，避免额外导入）
func indexByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// tailFile 读取文件尾部至多 maxBytes 字节（日志文件可能很大，只取最近记录）
