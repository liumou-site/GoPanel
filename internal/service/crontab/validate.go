// validate.go 调度表达式与辅助校验。
package crontab

import (
	"fmt"
	"strconv"
	"strings"
)

// cronFieldSpec 单个 cron 字段的取值范围与允许的名称。
type cronFieldSpec struct {
	min, max int
	names    map[string]int
}

var cronMonthNames = map[string]int{
	`jan`: 1, `feb`: 2, `mar`: 3, `apr`: 4, `may`: 5, `jun`: 6,
	`jul`: 7, `aug`: 8, `sep`: 9, `oct`: 10, `nov`: 11, `dec`: 12,
}

var cronWeekdayNames = map[string]int{
	`sun`: 0, `mon`: 1, `tue`: 2, `wed`: 3, `thu`: 4, `fri`: 5, `sat`: 6,
}

// cronFieldSpecs 分钟、小时、日、月、星期（0 与 7 都表示周日）。
var cronFieldSpecs = []cronFieldSpec{
	{0, 59, nil},
	{0, 23, nil},
	{1, 31, nil},
	{1, 12, cronMonthNames},
	{0, 7, cronWeekdayNames},
}

// cronShortcuts @ 形式的调度快捷方式
var cronShortcuts = map[string]struct{}{
	`@reboot`: {}, `@yearly`: {}, `@annually`: {}, `@monthly`: {},
	`@weekly`: {}, `@daily`: {}, `@midnight`: {}, `@hourly`: {},
}

// validCronSchedule 校验调度表达式：5 段标准 cron 或 @ 形式快捷方式。
// 逐字段校验取值范围、名称、区间与步长，避免把说明性注释误判为禁用任务。
func validCronSchedule(schedule string) bool {
	schedule = strings.TrimSpace(schedule)
	if strings.Compare(schedule, ``) == 0 {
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
	for i, field := range fields {
		if !validCronField(field, cronFieldSpecs[i]) {
			return false
		}
	}
	return true
}

// validCronField 校验一个逗号分隔的字段。
func validCronField(field string, spec cronFieldSpec) bool {
	if strings.Compare(field, ``) == 0 {
		return false
	}
	for _, item := range strings.Split(field, `,`) {
		if !validCronItem(item, spec) {
			return false
		}
	}
	return true
}

// validCronItem 校验一个区间项，支持 *、?、单值、a-b、*/n、a-b/n 与 a/n。
func validCronItem(item string, spec cronFieldSpec) bool {
	if strings.Compare(item, ``) == 0 {
		return false
	}
	parts := strings.Split(item, `/`)
	if len(parts) > 2 {
		return false
	}
	if len(parts) == 2 {
		step, err := strconv.Atoi(parts[1])
		if err != nil || step <= 0 {
			return false
		}
	}
	base := parts[0]
	if strings.Compare(base, `*`) == 0 || strings.Compare(base, `?`) == 0 {
		return true
	}
	if strings.Contains(base, `?`) {
		return false
	}
	bounds := strings.Split(base, `-`)
	if len(bounds) > 2 {
		return false
	}
	start, ok := cronFieldValue(bounds[0], spec)
	if !ok {
		return false
	}
	end := start
	if len(bounds) == 2 {
		end, ok = cronFieldValue(bounds[1], spec)
		if !ok {
			return false
		}
	}
	return start <= end
}

// cronFieldValue 解析数字或名称，并校验是否落入字段范围。
func cronFieldValue(raw string, spec cronFieldSpec) (int, bool) {
	if value, ok := spec.names[strings.ToLower(raw)]; ok {
		return value, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < spec.min || value > spec.max {
		return 0, false
	}
	return value, true
}

// wrapInvalid 包装参数错误
func wrapInvalid(msg string) error {
	return fmt.Errorf(`%w: %s`, ErrInvalidInput, msg)
}
