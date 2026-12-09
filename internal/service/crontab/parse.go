// parse.go crontab 行解析与格式化。
//
// 行分类：
//   - 环境变量行：VAR=value（仅展示，不作为任务编辑）；
//   - 任务行：user 型 5 段调度 + 命令；system/cron_d 型 6 段（user + 5 段）+ 命令；
//   - 禁用任务：行首 # 去掉后可解析为合法任务行；
//   - 备注注释：紧邻任务行上方的普通注释行，作为该任务的备注。
package crontab

import (
	"fmt"
	"strings"
)

// parseJobLine 解析一行 crontab 内容（enabled=false 表示行首注释）。
// 返回任务（type 决定是否含 user 字段）；非任务行返回 nil。
func parseJobLine(sourceType, raw string) *CronJob {
	trimmed := strings.TrimSpace(raw)
	if strings.Compare(trimmed, ``) == 0 {
		return nil
	}
	enabled := true
	content := trimmed
	if strings.HasPrefix(content, `#`) {
		enabled = false
		content = strings.TrimSpace(strings.TrimPrefix(content, `#`))
	}
	// 环境变量行（VAR=value），禁用态注释不重复识别
	if isEnvLine(content) {
		return nil
	}
	fields := strings.Fields(content)
	if len(fields) == 0 {
		return nil
	}
	job := &CronJob{Enabled: enabled}
	switch sourceType {
	case SourceTypeUser:
		// 用户型：5 段调度 + 命令；@ 形式为 @shortcut + 命令
		minFields := 5
		if strings.HasPrefix(fields[0], `@`) {
			minFields = 2
		}
		if len(fields) < minFields {
			return nil
		}
		if strings.HasPrefix(fields[0], `@`) {
			job.Schedule = fields[0]
			job.Command = strings.Join(fields[1:], ` `)
		} else {
			job.Schedule = strings.Join(fields[:5], ` `)
			job.Command = strings.Join(fields[5:], ` `)
		}
	default: // system / cron_d：m h dom mon dow user command（user 在第 6 段）
		if strings.HasPrefix(fields[0], `@`) {
			// 系统级文件的 @ 形式带 user 字段：@reboot root cmd
			if len(fields) < 3 {
				return nil
			}
			job.User = fields[1]
			job.Schedule = fields[0]
			job.Command = strings.Join(fields[2:], ` `)
		} else {
			if len(fields) < 7 {
				return nil
			}
			job.User = fields[5]
			job.Schedule = strings.Join(fields[:5], ` `)
			job.Command = strings.Join(fields[6:], ` `)
		}
	}
	if strings.Compare(job.Command, ``) == 0 {
		return nil
	}
	// 注释里的说明文字也满足「段数」条件，必须再校验调度与执行用户，
	// 否则 /etc/crontab 的图例、cron.d 的说明会被当成禁用任务。
	if !validCronSchedule(job.Schedule) {
		return nil
	}
	if strings.Compare(sourceType, SourceTypeUser) != 0 && !validCronUserName(job.User) {
		return nil
	}
	job.Enabled = enabled
	return job
}

// isEnvLine 是否为环境变量赋值行（VAR=value）
func isEnvLine(content string) bool {
	if strings.ContainsAny(content, " \t") {
		// 含空白时取第一段判断（如 "VAR = value" 属于非法 crontab 行，忽略）
		parts := strings.Fields(content)
		if len(parts) == 0 {
			return false
		}
		first := parts[0]
		return strings.Contains(first, `=`) && !strings.HasPrefix(first, `=`)
	}
	return strings.Contains(content, `=`) && !strings.HasPrefix(content, `=`)
}

// renderJobLine 把任务格式化回 crontab 行
func renderJobLine(sourceType string, job *CronJob) (string, error) {
	if job == nil {
		return ``, fmt.Errorf(`任务为空`)
	}
	schedule := strings.TrimSpace(job.Schedule)
	command := strings.TrimSpace(job.Command)
	if strings.Compare(schedule, ``) == 0 || strings.Compare(command, ``) == 0 {
		return ``, fmt.Errorf(`调度表达式与命令不能为空`)
	}
	if strings.ContainsAny(command, "\n\r") {
		return ``, fmt.Errorf(`命令不能包含换行`)
	}
	var line string
	switch sourceType {
	case SourceTypeUser:
		line = schedule + ` ` + command
	default:
		user := strings.TrimSpace(job.User)
		if strings.Compare(user, ``) == 0 {
			return ``, fmt.Errorf(`系统级定时任务必须指定执行用户`)
		}
		line = schedule + ` ` + user + ` ` + command
	}
	if !job.Enabled {
		return `# ` + line, nil
	}
	return line, nil
}

// cronSourcePath 解析来源文件的属主用户（user 型）
func spoolUserOf(path string) string {
	for _, dir := range spoolCandidates {
		if strings.HasPrefix(path, dir+`/`) {
			return strings.TrimPrefix(path, dir+`/`)
		}
	}
	return ``
}
