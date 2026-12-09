// waf_logs.go 审计日志解析（coraza / ModSecurity 并发审计格式）。
//
// coraza 审计日志为 ModSecurity 兼容的 Concurrent 格式：每个事务由若干
// 「--<id>-<段>-」分隔段组成（A 请求行 / B 请求头 / F 响应行 / K 命中消息与
// 处置动作 / Z 结束）。面板扫描 data/waf/audit/ 目录，按文件修改时间倒序
// 合并解析，提取 IP / 方法 / 路径 / 状态 / 命中规则消息 / 处置动作。
package waf

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
)

// 审计日志段边界：--<id>-<段>--（id 可含连字符，如 <unix>-<pid>-<seq>）
var (
	auditSegmentRe = regexp.MustCompile(`(?m)^--([0-9A-Za-z-]+)-([A-Z])--\s*$`)
	// 请求行（A 段）：GET /path HTTP/1.1
	requestLineRe = regexp.MustCompile(`(?m)^([A-Z]+)\s+(\S+)\s+HTTP/\d`)
	// 响应行（F 段）：HTTP/1.1 403 Forbidden
	responseLineRe = regexp.MustCompile(`(?m)^HTTP/\d+\.\d+\s+(\d+)`)
	// K 段消息：Message: Warning. Pattern match ... [msg "xxx"]
	messageRe = regexp.MustCompile(`(?m)^Message: .*?\[msg "([^"]+)"\]`)
	// K 段处置：Action: Intercepted (phase 2) / Action: Passed
	actionRe = regexp.MustCompile(`(?m)^Action:\s*([^\s(]+)`)
)

// LogCount 审计目录日志文件数（状态卡片粗计）。
func (s *Service) LogCount() int64 {
	entries, err := os.ReadDir(auditDir())
	if err != nil {
		return 0
	}
	var n int64
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), `.log`) {
			n++
		}
	}
	return n
}

// ListLogs 分页查询审计日志（文件按修改时间倒序，跨文件合并后截取分页）。
func (s *Service) ListLogs(query *wafdata.WafLogQuery) ([]wafdata.WafLogItem, int64, error) {
	entries, err := os.ReadDir(auditDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []wafdata.WafLogItem{}, 0, nil
		}
		return nil, 0, err
	}
	files := make([]os.FileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), `.log`) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			files = append(files, fi)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })

	items := make([]wafdata.WafLogItem, 0, 64)
	for _, fi := range files {
		data, rerr := os.ReadFile(filepath.Join(auditDir(), fi.Name()))
		if rerr != nil {
			continue
		}
		items = append(items, parseAuditLog(string(data))...)
	}
	total := int64(len(items))
	page, size := query.Page, query.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	start := (page - 1) * size
	if start >= len(items) {
		return []wafdata.WafLogItem{}, total, nil
	}
	end := start + size
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

// parseAuditLog 解析单个审计日志文件内容为条目列表。
func parseAuditLog(content string) []wafdata.WafLogItem {
	items := []wafdata.WafLogItem{}
	// 按段边界切分：idx 记录每个段的（偏移，id，段名）
	locs := auditSegmentRe.FindAllStringSubmatchIndex(content, -1)
	if len(locs) == 0 {
		return items
	}
	segments := make([]struct {
		start int
		end   int
		id    string
		part  string
	}, 0, len(locs))
	for i, loc := range locs {
		seg := struct {
			start int
			end   int
			id    string
			part  string
		}{start: loc[1], id: content[loc[2]:loc[3]], part: content[loc[4]:loc[5]]}
		if i+1 < len(locs) {
			seg.end = locs[i+1][0]
		} else {
			seg.end = len(content)
		}
		segments = append(segments, seg)
	}
	// 按事务 id 聚合段
	byID := map[string]map[string]string{}
	order := []string{}
	for _, seg := range segments {
		if strings.Compare(seg.part, `Z`) == 0 {
			continue // 结束标记不承载内容
		}
		if _, ok := byID[seg.id]; !ok {
			byID[seg.id] = map[string]string{}
			order = append(order, seg.id)
		}
		byID[seg.id][seg.part] = content[seg.start:seg.end]
	}
	for _, id := range order {
		parts := byID[id]
		item := wafdata.WafLogItem{Id: id}
		if m := requestLineRe.FindStringSubmatch(parts[`A`]); len(m) == 3 {
			item.Method, item.Uri = m[1], m[2]
		}
		if m := responseLineRe.FindStringSubmatch(parts[`F`]); len(m) == 2 {
			item.Status = m[1]
		}
		item.ClientIp = clientIPOf(parts[`B`])
		item.Time = timeOf(id)
		item.Messages = messagesOf(parts[`K`])
		item.Action = actionOf(parts[`K`])
		if strings.Compare(item.Method, ``) == 0 && item.Messages == nil {
			continue // 非事务内容（如目录索引）跳过
		}
		items = append(items, item)
	}
	return items
}

// clientIPOf 从 B 段提取客户端 IP（X-Real-IP / X-Forwarded-For / 无则空）。
func clientIPOf(part string) string {
	for _, header := range []string{`X-Real-IP`, `X-Forwarded-For`, `Client-IP`} {
		line := headerLine(part, header)
		if strings.Compare(line, ``) != 0 {
			return strings.TrimSpace(line)
		}
	}
	return ``
}

// headerLine 提取指定请求头首行值。
func headerLine(part, header string) string {
	for _, line := range strings.Split(part, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), strings.ToLower(header)+`:`) {
			return line[len(header)+1:]
		}
	}
	return ``
}

// messagesOf 从 K 段提取全部命中规则消息（[msg "..."]）。
func messagesOf(part string) []string {
	matches := messageRe.FindAllStringSubmatch(part, -1)
	msgs := []string{}
	seen := map[string]struct{}{}
	for _, m := range matches {
		msg := strings.TrimSpace(m[1])
		if strings.Compare(msg, ``) == 0 {
			continue
		}
		if _, ok := seen[msg]; ok {
			continue
		}
		seen[msg] = struct{}{}
		msgs = append(msgs, msg)
	}
	return msgs
}

// actionOf 从 K 段提取处置动作（Intercepted → blocked，其余 passed / detected）。
func actionOf(part string) string {
	if m := actionRe.FindStringSubmatch(part); len(m) == 2 {
		action := strings.ToLower(strings.TrimSpace(m[1]))
		switch action {
		case `intercepted`:
			return `blocked`
		case `passed`:
			return `detected`
		default:
			return action
		}
	}
	return `detected`
}

// timeOf 从事务 id 中解析时间（coraza 审计 id 形如 <unix>-<pid>-<id>，
// 解析失败返回原 id 前缀）。
func timeOf(id string) string {
	first := id
	if idx := strings.Index(id, `-`); idx > 0 {
		first = id[:idx]
	}
	return first
}
