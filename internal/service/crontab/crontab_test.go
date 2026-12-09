// crontab_test.go 定时任务管理单元测试：行解析、格式化、调度校验与 ID 定位。
package crontab

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseJobLine(t *testing.T) {
	// 用户型：5 段 + 命令
	job := parseJobLine(SourceTypeUser, `0 5 * * * /usr/bin/backup --full`)
	if job == nil || strings.Compare(job.Schedule, `0 5 * * *`) != 0 || strings.Compare(job.Command, `/usr/bin/backup --full`) != 0 || !job.Enabled {
		t.Fatalf("用户型解析异常: %+v", job)
	}
	// 用户型 @ 形式
	job = parseJobLine(SourceTypeUser, `@daily /usr/bin/cleanup`)
	if job == nil || strings.Compare(job.Schedule, `@daily`) != 0 || strings.Compare(job.Command, `/usr/bin/cleanup`) != 0 {
		t.Fatalf("@ 形式解析异常: %+v", job)
	}
	// 系统型：user + 5 段 + 命令
	job = parseJobLine(SourceTypeSystem, `17 * * * * root cd / && run-parts --report /etc/cron.hourly`)
	if job == nil || strings.Compare(job.User, `root`) != 0 || strings.Compare(job.Schedule, `17 * * * *`) != 0 || strings.Compare(job.Command, `cd / && run-parts --report /etc/cron.hourly`) != 0 {
		t.Fatalf("系统型解析异常: %+v", job)
	}
	// 系统型 @ 形式（带 user）
	job = parseJobLine(SourceTypeCronD, `@reboot root /usr/bin/init-thing`)
	if job == nil || strings.Compare(job.User, `root`) != 0 || strings.Compare(job.Schedule, `@reboot`) != 0 {
		t.Fatalf("系统 @ 形式解析异常: %+v", job)
	}
	// 禁用任务（行首注释）
	job = parseJobLine(SourceTypeUser, `# 0 5 * * * /usr/bin/backup`)
	if job == nil || job.Enabled {
		t.Fatalf("注释任务应解析为禁用: %+v", job)
	}
	// 环境变量行 / 注释 / 空行不是任务
	for _, line := range []string{`PATH=/usr/bin`, `# 这是普通注释`, ``, `# MAILTO=root@example.com`} {
		if parseJobLine(SourceTypeUser, line) != nil {
			t.Fatalf("%q 不应解析为任务", line)
		}
	}
	// 去注释后为空的行（原先会 panic: index out of range [0] with length 0）
	for _, line := range []string{`#`, `# #`, `##`, `#   `, `# # #`} {
		for _, typ := range []string{SourceTypeUser, SourceTypeSystem, SourceTypeCronD} {
			if parseJobLine(typ, line) != nil {
				t.Fatalf("%q (%s) 不应解析为任务", line, typ)
			}
		}
	}
	// 段数不足
	if parseJobLine(SourceTypeUser, `0 5 * *`) != nil {
		t.Fatal("4 段不应解析为任务")
	}
	// 系统级说明性注释：段数看似够，但调度 / 用户不是合法 cron，不能当成禁用任务
	prose := []struct {
		sourceType string
		line       string
	}{
		{SourceTypeCronD, `# Automatically generated file - do not edit`},
		{SourceTypeCronD, `# TRIM the first Sunday of`},
		{SourceTypeCronD, `# every`},
		{SourceTypeSystem, `# Unlike any other crontab you don't have to run`},
		{SourceTypeSystem, `# | | .---------- day of month (1 - 31)`},
		{SourceTypeSystem, `# | | | | .---- day of week`},
		{SourceTypeSystem, `# | | | | |`},
	}
	for _, tc := range prose {
		if job := parseJobLine(tc.sourceType, tc.line); job != nil {
			t.Fatalf("%q 是说明性注释，不应解析为任务: %+v", tc.line, job)
		}
	}
}

func TestParseJobLineSkipsProseButKeepsDisabledTask(t *testing.T) {
	// 紧邻任务的普通注释不会被当成任务；真正的注释任务仍保留 enabled=false
	disabled := parseJobLine(SourceTypeCronD, `# 0 5 * * * root /usr/bin/backup`)
	if disabled == nil || disabled.Enabled || strings.Compare(disabled.Schedule, `0 5 * * *`) != 0 || strings.Compare(disabled.User, `root`) != 0 {
		t.Fatalf("合法禁用任务解析异常: %+v", disabled)
	}
}

func TestParseSourceFileSkipsSystemHeaderComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), `crontab`)
	content := `# /etc/crontab: system-wide crontab
# Unlike any other crontab you don't have to run the crontab command
# command to install the new version when you edit this file

SHELL=/bin/sh
PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin

# Example of job definition:
# .---------------- minute (0 - 59)
# |  .------------- hour (0 - 23)
# |  |  .---------- day of month (1 - 31)
# |  |  |  .------- month (1 - 12) OR jan,feb,mar,apr ...
# |  |  |  |  .---- day of week (0 - 6) (Sunday=0 or 7)
# |  |  |  |  |
# *  *  *  *  * user-name command to be executed
17 * * * * root cd / && run-parts --report /etc/cron.hourly
25 6 * * * root test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.daily; }
47 6 * * 7 root test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.weekly; }
52 6 1 * * root test -x /usr/sbin/anacron || { cd / && run-parts --report /etc/cron.monthly; }
# 0 5 * * * root /usr/bin/backup
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入临时 crontab 失败: %v", err)
	}
	jobs := parseSourceFile(&CronSource{Path: path, Type: SourceTypeSystem, Exists: true})
	if len(jobs) != 5 {
		t.Fatalf("应只解析 4 条启用任务 + 1 条禁用任务，实际 %d 条: %+v", len(jobs), jobs)
	}
	for i, job := range jobs[:4] {
		if !job.Enabled {
			t.Fatalf("第 %d 条启用任务解析异常: %+v", i+1, job)
		}
	}
	if strings.Contains(jobs[0].Remark, `|`) || strings.Contains(jobs[0].Remark, `Example`) {
		t.Fatalf("图例块不应挂到首条任务备注: %q", jobs[0].Remark)
	}
	if jobs[4].Enabled {
		t.Fatalf("末尾注释任务应保持禁用: %+v", jobs[4])
	}
}

func TestRenderJobLine(t *testing.T) {
	// 用户型
	line, err := renderJobLine(SourceTypeUser, &CronJob{Schedule: `0 5 * * *`, Command: `run.sh`, Enabled: true})
	if err != nil || strings.Compare(line, `0 5 * * * run.sh`) != 0 {
		t.Fatalf("用户型渲染异常: %q %v", line, err)
	}
	// 禁用 = 注释
	line, _ = renderJobLine(SourceTypeUser, &CronJob{Schedule: `@reboot`, Command: `init`, Enabled: false})
	if strings.Compare(line, `# @reboot init`) != 0 {
		t.Fatalf("禁用渲染异常: %q", line)
	}
	// 系统型必须带 user
	if _, err := renderJobLine(SourceTypeSystem, &CronJob{Schedule: `0 5 * * *`, Command: `run`, Enabled: true}); err == nil {
		t.Fatal("系统型缺 user 应报错")
	}
	// 命令换行拒绝
	if _, err := renderJobLine(SourceTypeUser, &CronJob{Schedule: `0 5 * * *`, Command: "a\nb", Enabled: true}); err == nil {
		t.Fatal("命令含换行应报错")
	}
}

func TestValidCronSchedule(t *testing.T) {
	valid := []string{
		`0 5 * * *`, `*/5 * * * *`, `0 0 1 1 *`, `@daily`, `@reboot`,
		`0 9 * * 1-5`, `0 0 * * MON`, `0 0 * * 7`, `0 0 * JAN-MAR *`,
		`5/15 * * * *`, `0 0 * * SUN-SAT`, `0 0 * * 0-7`, `0 0 * * mon-fri/2`,
	}
	for _, s := range valid {
		if !validCronSchedule(s) {
			t.Errorf("%q 应为合法调度", s)
		}
	}
	invalid := []string{
		``, `0 5 * *`, `0 5 * * * *`, `@minutely`, `@every 1h`,
		`0 5 * * * ; rm -rf`, `0 5 * * * extra field here`,
		`Automatically generated file - do`, `0 99 * * *`, `0 0 32 * *`,
		`0 0 * 13 *`, `0 0 * * 8`, `0 0 * * FOO`, `1,,2 * * * *`,
		`*/0 * * * *`, `0 0 * * MON-SUN`, `0 0 * * 5-7/0`, `0 0 * * 1-`,
	}
	for _, s := range invalid {
		if validCronSchedule(s) {
			t.Errorf("%q 应为非法调度", s)
		}
	}
}

func TestSourcePathAndNames(t *testing.T) {
	if _, err := resolveSourcePath(SourceTypeUser, `../evil`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法用户名应拒绝, got %v", err)
	}
	if _, err := resolveSourcePath(SourceTypeCronD, `../evil`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法文件名应拒绝, got %v", err)
	}
	if !validCronFileName(`gopanel-backup`) || validCronFileName(`.hidden`) || validCronFileName(`a b`) {
		t.Fatal("cron.d 文件名校验异常")
	}
	if !validCronUserName(`www-data`) || validCronUserName(`..`) {
		t.Fatal("用户名校验异常")
	}
	if strings.Compare(spoolUserOf(`/var/spool/cron/crontabs/root`), `root`) != 0 {
		t.Fatal("spool 属主解析异常")
	}
	if strings.Compare(sourceTypeOf(`/etc/crontab`), SourceTypeSystem) != 0 {
		t.Fatal("/etc/crontab 类型判定异常")
	}
}
