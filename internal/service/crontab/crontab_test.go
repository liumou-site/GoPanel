// crontab_test.go 定时任务管理单元测试：行解析、格式化、调度校验与 ID 定位。
package crontab

import (
	"errors"
	"testing"
)

func TestParseJobLine(t *testing.T) {
	// 用户型：5 段 + 命令
	job := parseJobLine(SourceTypeUser, `0 5 * * * /usr/bin/backup --full`)
	if job == nil || job.Schedule != `0 5 * * *` || job.Command != `/usr/bin/backup --full` || !job.Enabled {
		t.Fatalf("用户型解析异常: %+v", job)
	}
	// 用户型 @ 形式
	job = parseJobLine(SourceTypeUser, `@daily /usr/bin/cleanup`)
	if job == nil || job.Schedule != `@daily` || job.Command != `/usr/bin/cleanup` {
		t.Fatalf("@ 形式解析异常: %+v", job)
	}
	// 系统型：user + 5 段 + 命令
	job = parseJobLine(SourceTypeSystem, `17 * * * * root cd / && run-parts --report /etc/cron.hourly`)
	if job == nil || job.User != `root` || job.Schedule != `17 * * * *` || job.Command != `cd / && run-parts --report /etc/cron.hourly` {
		t.Fatalf("系统型解析异常: %+v", job)
	}
	// 系统型 @ 形式（带 user）
	job = parseJobLine(SourceTypeCronD, `@reboot root /usr/bin/init-thing`)
	if job == nil || job.User != `root` || job.Schedule != `@reboot` {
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
}

func TestRenderJobLine(t *testing.T) {
	// 用户型
	line, err := renderJobLine(SourceTypeUser, &CronJob{Schedule: `0 5 * * *`, Command: `run.sh`, Enabled: true})
	if err != nil || line != `0 5 * * * run.sh` {
		t.Fatalf("用户型渲染异常: %q %v", line, err)
	}
	// 禁用 = 注释
	line, _ = renderJobLine(SourceTypeUser, &CronJob{Schedule: `@reboot`, Command: `init`, Enabled: false})
	if line != `# @reboot init` {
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
	valid := []string{`0 5 * * *`, `*/5 * * * *`, `0 0 1 1 *`, `@daily`, `@reboot`, `0 9 * * 1-5`, `0 0 * * MON`}
	for _, s := range valid {
		if !validCronSchedule(s) {
			t.Errorf("%q 应为合法调度", s)
		}
	}
	invalid := []string{``, `0 5 * *`, `0 5 * * * *`, `@minutely`, `0 5 * * * ; rm -rf`, `0 5 * * * extra field here`}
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
	if spoolUserOf(`/var/spool/cron/crontabs/root`) != `root` {
		t.Fatal("spool 属主解析异常")
	}
	if sourceTypeOf(`/etc/crontab`) != SourceTypeSystem {
		t.Fatal("/etc/crontab 类型判定异常")
	}
}

func TestAvailableGating(t *testing.T) {
	// 二进制宿主机安装：定时任务管理始终可用
	if !Available() {
		t.Fatal("二进制宿主机安装下定时任务管理应始终可用")
	}
}
