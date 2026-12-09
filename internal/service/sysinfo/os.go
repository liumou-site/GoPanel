package sysinfo

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"
)

// osReleasePaths 发行版信息文件候选路径（非 Linux 或极简镜像下可能缺失）
var osReleasePaths = []string{`/etc/os-release`, `/usr/lib/os-release`}

// osRelease 解析 /etc/os-release，返回展示名称与发行版标识
func osRelease() (name, family string) {
	for _, path := range osReleasePaths {
		lines := readLines(path)
		if len(lines) == 0 {
			continue
		}
		values := make(map[string]string, len(lines))
		for _, line := range lines {
			key, value, ok := cut(line, `=`)
			if !ok {
				continue
			}
			values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
		family = values[`ID`]
		// PRETTY_NAME 最完整，缺失时用 NAME + VERSION 拼装
		name = values[`PRETTY_NAME`]
		if strings.Compare(name, ``) == 0 {
			name = trimLabel(values[`NAME`] + ` ` + values[`VERSION`])
		}
		if strings.Compare(name, ``) != 0 {
			return name, family
		}
	}
	return ``, ``
}

// cpuModelKeys CPU 型号字段候选（按优先级排序；键名与值以冒号分隔）
var cpuModelKeys = []string{`model name`, `Model`, `Hardware`, `cpu model`, `Processor`}

// cpuModel 读取 CPU 型号（x86 取 model name，ARM 取 Hardware / Processor）
//
// 逐行解析「键: 值」，仅在键名匹配时取值，避免把 "processor: 0"
// 这类数值行误判为型号（数值型 processor 字段本身也不含型号信息）。
func cpuModel() string {
	for _, line := range readLines(`/proc/cpuinfo`) {
		key, value, ok := cutKV(line)
		if !ok || strings.Compare(value, ``) == 0 || isNumeric(value) {
			continue
		}
		for _, want := range cpuModelKeys {
			if equalFold(key, want) {
				return trimLabel(value)
			}
		}
	}
	return ``
}

// bootTime 读取开机时间（/proc/stat 的 btime，缺失时按 /proc/uptime 折算）
func bootTime() int64 {
	for _, line := range readLines(`/proc/stat`) {
		if value, ok := keyValue(line, `btime`); ok {
			return util.ToInt64FromUint64(parseUint(value))
		}
	}
	fields := splitFields(readText(`/proc/uptime`))
	if len(fields) == 0 {
		return 0
	}
	seconds := parseFloat(fields[0])
	return time.Now().Add(-time.Duration(seconds * float64(time.Second))).Unix()
}
