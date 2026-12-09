// filter.go 定时任务列表的组合筛选（纯函数，与 ops.go 的文件读写分离）。
package crontab

import "strings"

// CronQuery 定时任务查询条件（多条件 AND 组合，字段留空表示不限制）。
type CronQuery struct {
	Keyword string `json:"keyword"` // 关键字：命令 / 备注 / 调度表达式 / 来源文件
	Type    string `json:"type"`    // 来源类型：user / system / cron_d / 空=全部
	User    string `json:"user"`    // 执行用户精确匹配（如 root）/ 空=全部
	Enabled string `json:"enabled"` // 状态：true=已启用 / false=已禁用 / 空=全部
}

// filterJobs 按条件过滤任务列表
func filterJobs(jobs []*CronJob, q *CronQuery) []*CronJob {
	if q == nil {
		return jobs
	}
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	jobType := strings.ToLower(strings.TrimSpace(q.Type))
	user := strings.TrimSpace(q.User)
	enabled := strings.ToLower(strings.TrimSpace(q.Enabled))
	if strings.Compare(keyword, ``) == 0 && strings.Compare(jobType, ``) == 0 && strings.Compare(user, ``) == 0 && strings.Compare(enabled, ``) == 0 {
		return jobs
	}
	out := make([]*CronJob, 0, len(jobs))
	for _, job := range jobs {
		if job == nil {
			continue
		}
		if strings.Compare(jobType, ``) != 0 && strings.Compare(strings.ToLower(job.Type), jobType) != 0 {
			continue
		}
		if strings.Compare(user, ``) != 0 && !strings.EqualFold(job.User, user) {
			continue
		}
		if !matchEnabled(job.Enabled, enabled) {
			continue
		}
		if strings.Compare(keyword, ``) != 0 && !matchCronKeyword(job, keyword) {
			continue
		}
		out = append(out, job)
	}
	return out
}

// matchEnabled 状态筛选：true=已启用 / false=已禁用 / 其余不限制
func matchEnabled(enabled bool, want string) bool {
	switch want {
	case `true`:
		return enabled
	case `false`:
		return !enabled
	}
	return true
}

// matchCronKeyword 关键字匹配（命令 / 备注 / 调度表达式 / 来源文件 / 执行用户）
func matchCronKeyword(job *CronJob, keyword string) bool {
	fields := []string{job.Command, job.Remark, job.Schedule, job.Source, job.User}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}
