// ops.go crontab 文件的读取、列表与任务增删改。
//
// 全部写操作走「读全文件 → 定位行 → 改写 → 原子写回 → 权限属主修正」，
// 与 authorized_keys 管理一致的策略；cron 守护进程经 inotify 自动感知。
package crontab

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// filePerm crontab 文件权限
const (
	spoolFileMode  = os.FileMode(0o600) // 用户 crontab（cron 要求不可被其他用户读写）
	systemFileMode = os.FileMode(0o644) // /etc/crontab 与 /etc/cron.d/*
)

// Sources 列出可管理的 crontab 来源文件
func Sources() []*CronSource {
	sources := []*CronSource{}
	seen := map[string]struct{}{}
	add := func(path, sourceType, owner string) {
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		sources = append(sources, &CronSource{Path: path, Type: sourceType, User: owner, Exists: fileExists(path)})
	}
	// 用户 crontab（Debian 系 / RHEL 系目录）
	for _, dir := range spoolCandidates {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || strings.HasPrefix(entry.Name(), `.`) {
				continue
			}
			add(filepath.Join(dir, entry.Name()), SourceTypeUser, entry.Name())
		}
	}
	// 系统级
	add(`/etc/crontab`, SourceTypeSystem, ``)
	if entries, err := os.ReadDir(`/etc/cron.d`); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || strings.HasPrefix(entry.Name(), `.`) {
				continue
			}
			add(filepath.Join(`/etc/cron.d`, entry.Name()), SourceTypeCronD, ``)
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Path < sources[j].Path })
	return sources
}

// List 列出定时任务（环境变量行跳过，普通注释行作为紧邻任务的备注）；
// 支持来源类型 / 执行用户 / 启用状态 / 关键字组合筛选，条件为空时返回全量
func (s *Service) List(q *CronQuery) *CronListResult {
	result := &CronListResult{Jobs: []*CronJob{}, Sources: []*CronSource{}}
	result.Sources = Sources()
	for _, source := range result.Sources {
		if !source.Exists {
			continue
		}
		result.Jobs = append(result.Jobs, parseSourceFile(source)...)
	}
	result.Jobs = filterJobs(result.Jobs, q)
	result.Total = len(result.Jobs)
	return result
}

// parseSourceFile 解析单个 crontab 文件
func parseSourceFile(source *CronSource) []*CronJob {
	data, err := os.ReadFile(source.Path)
	if err != nil {
		return nil
	}
	jobs := []*CronJob{}
	remark := []string{} // 待归属的备注注释
	for i, raw := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(raw)
		switch {
		case strings.Compare(trimmed, ``) == 0:
			remark = remark[:0]
			continue
		case strings.HasPrefix(trimmed, `#`):
			// 注释行：去掉 # 后若仍是任务行则为禁用任务，否则视作下方任务的备注。
			// /etc/crontab 的图例块里也有一行 * * * * * user-name command...，
			// 语法上像禁用任务，但块内出现图例线时必须整体当作说明文字。
			job := parseJobLine(source.Type, trimmed)
			if job != nil && !looksLikeCronTemplate(remark) {
				job.Source = source.Path
				job.Type = source.Type
				job.User = firstNonEmptyStr(job.User, source.User)
				job.Line = i + 1
				job.ID = jobID(source.Path, job.Line, trimmed)
				job.Remark = strings.Join(remark, ` `)
				jobs = append(jobs, job)
				remark = remark[:0]
				continue
			}
			remark = append(remark, strings.TrimPrefix(trimmed, `#`))
			continue
		default:
			job := parseJobLine(source.Type, raw)
			if job != nil {
				job.Source = source.Path
				job.Type = source.Type
				job.User = firstNonEmptyStr(job.User, source.User)
				job.Line = i + 1
				job.ID = jobID(source.Path, job.Line, trimmed)
				if looksLikeCronTemplate(remark) {
					remark = remark[:0]
				}
				job.Remark = strings.Join(remark, ` `)
				jobs = append(jobs, job)
			}
			remark = remark[:0]
		}
	}
	return jobs
}

// looksLikeCronTemplate 注释块是否为 /etc/crontab 的图例 / 模板。
// 图例里含 .--- 分隔线（|  .------------- hour 等），正常任务备注极少出现；
// 命中后整块不参与任务解析，避免把模板行 * * * * * user-name command... 当成禁用任务。
func looksLikeCronTemplate(lines []string) bool {
	for _, line := range lines {
		if strings.Contains(line, `.---`) {
			return true
		}
	}
	return false
}

// firstNonEmptyStr 取首个非空字符串
func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if strings.Compare(strings.TrimSpace(v), ``) != 0 {
			return v
		}
	}
	return ``
}
