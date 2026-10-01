// validate.go 调度表达式与辅助校验。
package crontab

import (
	"fmt"
	"regexp"
	"strings"
)

// cronFieldRe 单字段合法字符：数字、名称（MON/jan）、*、,、-、/
var cronFieldRe = regexp.MustCompile(`^[0-9A-Za-z*,\-/?]+$`)

// cronShortcuts @ 形式的调度快捷方式
var cronShortcuts = map[string]struct{}{
	`@reboot`: {}, `@yearly`: {}, `@annually`: {}, `@monthly`: {},
	`@weekly`: {}, `@daily`: {}, `@midnight`: {}, `@hourly`: {},
}

// validCronSchedule 校验调度表达式：5 段标准 cron 或 @ 形式快捷方式
func validCronSchedule(schedule string) bool {
	schedule = strings.TrimSpace(schedule)
	if schedule == `` {
		return false
	}
	lower := strings.ToLower(schedule)
	if strings.HasPrefix(lower, `@`) {
		_, ok := cronShortcuts[lower]
		return ok
	}
	fields := strings.Fields(schedule)
	if len(fields) != 5 {
		return false
	}
	for _, field := range fields {
		if !cronFieldRe.MatchString(field) {
			return false
		}
	}
	return true
}

// wrapInvalid 包装参数错误
func wrapInvalid(msg string) error {
	return fmt.Errorf(`%w: %s`, ErrInvalidInput, msg)
}
