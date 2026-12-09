// login_parse.go SSH 登录日志读取：tail 日志文件、合并多源、过滤分页。
package sshmanager

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// tailFile 读取文件末尾 maxBytes 字节（截断首行避免半行）
func tailFile(path string, maxBytes int64) ([]byte, error) {
	// #nosec G304 -- 路径为受控日志路径（服务内解析的 auth.log 等）
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size <= 0 {
		return nil, nil
	}
	start := int64(0)
	if size > maxBytes {
		start = size - maxBytes
	}
	buf := make([]byte, size-start)
	if _, err := f.ReadAt(buf, start); err != nil {
		return nil, err
	}
	if start > 0 {
		// 丢弃可能被截断的首行
		if i := indexByte(buf, '\n'); i >= 0 {
			buf = buf[i+1:]
		}
	}
	return buf, nil
}

// readAuthLogs 读取认证日志（按时间倒序合并）
func readAuthLogs(files []authLogPath) ([]*sshdata.LoginRecord, []string, error) {
	var (
		records []*sshdata.LoginRecord
		used    []string
		errs    []string
	)
	for _, f := range files {
		data, err := tailFile(f.Path, maxLogReadSize)
		if err != nil {
			if !os.IsNotExist(err) {
				errs = append(errs, fmt.Sprintf(`%s: %v`, f.Path, err))
			}
			continue
		}
		if len(data) == 0 {
			continue
		}
		used = append(used, f.Path)
		if strings.Compare(f.Source, `wtmp`) == 0 {
			records = append(records, parseWtmp(data)...)
			continue
		}
		records = append(records, parseAuthLog(f.Source, string(data))...)
	}
	if len(used) == 0 && len(errs) > 0 {
		return nil, nil, errors.New(strings.Join(errs, `; `))
	}
	// 时间倒序（最近登录在最前）
	sort.SliceStable(records, func(i, j int) bool { return records[i].Time > records[j].Time })
	return records, used, nil
}

// filterAndPage 过滤 + 分页
func filterAndPage(records []*sshdata.LoginRecord, q *sshdata.LoginQuery) *sshdata.LoginLogResult {
	if q == nil {
		q = &sshdata.LoginQuery{}
	}
	page, size := q.Page, q.Size
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 500 {
		size = 20
	}
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	filtered := make([]*sshdata.LoginRecord, 0, len(records))
	for _, r := range records {
		if r == nil {
			continue
		}
		if !q.Since.IsZero() && r.Time > 0 && r.Time < q.Since.Unix() {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(q.Success)) {
		case `Y`:
			if !r.Success {
				continue
			}
		case `N`:
			if r.Success {
				continue
			}
		}
		if strings.Compare(keyword, ``) != 0 {
			hay := strings.ToLower(r.User + ` ` + r.IP + ` ` + r.Method + ` ` + r.TTY + ` ` + r.Hostname)
			if !strings.Contains(hay, keyword) {
				continue
			}
		}
		filtered = append(filtered, r)
	}
	total := len(filtered)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	return &sshdata.LoginLogResult{
		List:  filtered[start:end],
		Total: total,
		Page:  page,
		Size:  size,
	}
}
