// filter_test.go 定时任务组合筛选的单元测试。
package crontab

import (
	"strings"
	"testing"
)

func TestFilterJobs(t *testing.T) {
	jobs := []*CronJob{
		{ID: `a`, Type: SourceTypeUser, User: `root`, Command: `/usr/bin/backup`, Schedule: `0 2 * * *`, Enabled: true},
		{ID: `b`, Type: SourceTypeCronD, User: `www-data`, Command: `php /var/www/cron.php`, Remark: `站点任务`, Enabled: false},
		{ID: `c`, Type: SourceTypeSystem, User: `root`, Command: `apt clean`, Schedule: `@daily`, Enabled: true},
	}
	cases := []struct {
		name  string
		query *CronQuery
		want  []string
	}{
		{name: `无条件返回全量`, query: &CronQuery{}, want: []string{`a`, `b`, `c`}},
		{name: `来源类型`, query: &CronQuery{Type: `cron_d`}, want: []string{`b`}},
		{name: `执行用户`, query: &CronQuery{User: `root`}, want: []string{`a`, `c`}},
		{name: `已启用`, query: &CronQuery{Enabled: `true`}, want: []string{`a`, `c`}},
		{name: `已禁用`, query: &CronQuery{Enabled: `false`}, want: []string{`b`}},
		{name: `关键字命中备注`, query: &CronQuery{Keyword: `站点`}, want: []string{`b`}},
		{name: `关键字命中命令`, query: &CronQuery{Keyword: `APT`}, want: []string{`c`}},
		{name: `用户+状态组合`, query: &CronQuery{User: `root`, Enabled: `false`}, want: []string{}},
		{name: `类型+用户组合`, query: &CronQuery{Type: `system`, User: `root`}, want: []string{`c`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := filterJobs(jobs, tc.query)
			if len(got) != len(tc.want) {
				t.Fatalf(`filterJobs(%+v) 命中 %d 条，期望 %d 条`, tc.query, len(got), len(tc.want))
			}
			for i, job := range got {
				if strings.Compare(job.ID, tc.want[i]) != 0 {
					t.Fatalf(`filterJobs(%+v)[%d] = %s，期望 %s`, tc.query, i, job.ID, tc.want[i])
				}
			}
		})
	}
}

func TestFilterJobsNilQuery(t *testing.T) {
	jobs := []*CronJob{{ID: `a`}}
	if got := filterJobs(jobs, nil); len(got) != 1 {
		t.Fatalf(`nil 查询条件应原样返回`)
	}
}
