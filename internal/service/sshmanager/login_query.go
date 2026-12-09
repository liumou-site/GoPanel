package sshmanager

// login_query.go SSH 登录日志查询入口与系统账号枚举。
// 日志解析与分页见 loginlog.go；从 service.go 抽离以控制单文件行数。

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"

	sshdata "cnb.cool/liumou178/GoPanel/internal/model/ssh"
)

// authLogCandidates 认证日志候选路径（容器内需挂载 /var/log）
var authLogCandidates = []authLogPath{
	{Path: `/var/log/secure`, Source: `secure`},
	{Path: `/var/log/auth.log`, Source: `auth.log`},
	{Path: `/var/log/auth.log.1`, Source: `auth.log.1`},
	{Path: `/var/log/secure.1`, Source: `secure.1`},
	{Path: `/var/log/wtmp`, Source: `wtmp`},
}

// systemUsers 读取可用于登录的系统账号（shell 非 nologin/false）
func (s *Service) systemUsers() []string {
	names := make([]string, 0, 16)
	f, err := os.Open(s.resolve(`/etc/passwd`))
	if err != nil {
		return []string{`root`}
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), `:`)
		if len(fields) < 7 {
			continue
		}
		shell := fields[6]
		if strings.HasSuffix(shell, `nologin`) || strings.HasSuffix(shell, `false`) || strings.Compare(shell, ``) == 0 {
			continue
		}
		names = append(names, fields[0])
	}
	if len(names) == 0 {
		names = append(names, `root`)
	}
	sort.Strings(names)
	return names
}

// LoginLogs 查询 SSH 登录日志
func (s *Service) LoginLogs(q *sshdata.LoginQuery) (*sshdata.LoginLogResult, error) {
	files := s.authLogFiles(q)
	if len(files) == 0 {
		return &sshdata.LoginLogResult{List: []*sshdata.LoginRecord{}, Total: 0, Page: 1, Size: 20, Files: []string{}}, nil
	}
	records, used, err := readAuthLogs(files)
	if err != nil {
		return nil, fmt.Errorf(`读取 SSH 登录日志失败: %v`, err)
	}
	result := filterAndPage(records, q)
	result.Files = used
	return result, nil
}

// authLogFiles 按查询条件挑选日志文件
func (s *Service) authLogFiles(q *sshdata.LoginQuery) []authLogPath {
	only := ``
	if q != nil {
		only = strings.ToLower(strings.TrimSpace(q.Source))
	}
	out := make([]authLogPath, 0, len(authLogCandidates))
	for _, c := range authLogCandidates {
		if strings.Compare(only, ``) != 0 && strings.Compare(only, `all`) != 0 {
			switch only {
			case `wtmp`:
				if strings.Compare(c.Source, `wtmp`) != 0 {
					continue
				}
			case `secure`:
				if !strings.HasPrefix(c.Source, `secure`) {
					continue
				}
			case `auth`, `auth.log`:
				if !strings.HasPrefix(c.Source, `auth`) {
					continue
				}
			}
		}
		if _, err := os.Stat(s.resolve(c.Path)); err == nil {
			out = append(out, authLogPath{Path: s.resolve(c.Path), Source: c.Source})
		}
	}
	return out
}
