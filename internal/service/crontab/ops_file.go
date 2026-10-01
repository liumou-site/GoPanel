// ops_file.go crontab 文件级操作：来源解析、读写与权限属主修正。
//
// 全部写操作走「读全文件 → 改写 → 临时文件原子替换 → 权限属主修正」，
// 用户 crontab 0600 并 chown 到对应用户（cron 要求），系统级 0644。
package crontab

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolveSourcePath 创建任务时把「来源类型 + 目标」解析为文件路径。
// user 型目标为用户名；cron_d 型目标为 /etc/cron.d 下的文件名；
// system 型固定 /etc/crontab。
func resolveSourcePath(sourceType, target string) (string, error) {
	switch sourceType {
	case SourceTypeUser:
		if !validCronUserName(target) {
			return ``, fmt.Errorf(`%w: 非法的用户名 %q`, ErrInvalidInput, target)
		}
		// 优先写入已存在的文件，都未存在时按系统风格选择目录
		for _, dir := range spoolCandidates {
			path := filepath.Join(dir, target)
			if fileExists(path) {
				return path, nil
			}
		}
		dir := spoolCandidates[0]
		if _, err := os.Stat(spoolCandidates[0]); err != nil {
			if len(spoolCandidates) > 1 {
				if _, err2 := os.Stat(spoolCandidates[1]); err2 == nil {
					dir = spoolCandidates[1]
				}
			}
		}
		return filepath.Join(dir, target), nil
	case SourceTypeSystem:
		return `/etc/crontab`, nil
	case SourceTypeCronD:
		name := strings.TrimSpace(target)
		if !validCronFileName(name) {
			return ``, fmt.Errorf(`%w: 非法的文件名 %q`, ErrInvalidInput, target)
		}
		return filepath.Join(`/etc/cron.d`, name), nil
	}
	return ``, fmt.Errorf(`%w: 未知的来源类型 %q`, ErrInvalidInput, sourceType)
}

// Create 新增定时任务并追加到目标文件
func (s *Service) Create(req *CreateRequest) (*CronJob, error) {
	if !Available() {
		return nil, ErrUnavailable
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	path, err := resolveSourcePath(req.Type, req.Target)
	if err != nil {
		return nil, err
	}
	sourceType := sourceTypeOf(path)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	line, err := renderJobLine(sourceType, &CronJob{
		User:     req.User,
		Schedule: req.Schedule,
		Command:  req.Command,
		Enabled:  enabled,
	})
	if err != nil {
		return nil, err
	}
	content := line
	if remark := strings.TrimSpace(req.Remark); remark != `` {
		if strings.Contains(remark, "\n") {
			return nil, fmt.Errorf(`%w: 备注不能包含换行`, ErrInvalidInput)
		}
		content = `# ` + remark + "\n" + line
	}
	if err := appendCrontab(path, content+"\n"); err != nil {
		return nil, err
	}
	// 新任务追加在文件末尾，回读最后一个任务返回
	jobs := parseSourceFile(&CronSource{Path: path, Type: sourceType, User: spoolUserOf(path), Exists: true})
	if len(jobs) > 0 {
		return jobs[len(jobs)-1], nil
	}
	return nil, fmt.Errorf(`%w: 任务已写入但回读失败，请刷新列表`, ErrNotFound)
}

// Update 更新任务（按 ID 定位行，支持改调度 / 命令 / 用户 / 启用态；备注不可改）
func (s *Service) Update(id string, req *UpdateRequest) (*CronJob, error) {
	if !Available() {
		return nil, ErrUnavailable
	}
	job, lines, sourceType, ok := locateByID(id)
	if !ok {
		return nil, fmt.Errorf(`%w: 任务不存在或文件已变更，请刷新后重试`, ErrNotFound)
	}
	job.Schedule = req.Schedule
	job.Command = req.Command
	job.Enabled = req.Enabled
	if sourceType != SourceTypeUser && strings.TrimSpace(req.User) != `` {
		job.User = req.User
	}
	line, err := renderJobLine(sourceType, job)
	if err != nil {
		return nil, err
	}
	lines[job.Line-1] = line
	if err := writeCrontab(job.Source, lines); err != nil {
		return nil, err
	}
	job.ID = jobID(job.Source, job.Line, line)
	return job, nil
}

// Toggle 启用 / 禁用任务（行首注释切换）
func (s *Service) Toggle(id string, enabled bool) (*CronJob, error) {
	if !Available() {
		return nil, ErrUnavailable
	}
	job, lines, sourceType, ok := locateByID(id)
	if !ok {
		return nil, fmt.Errorf(`%w: 任务不存在或文件已变更，请刷新后重试`, ErrNotFound)
	}
	job.Enabled = enabled
	line, err := renderJobLine(sourceType, job)
	if err != nil {
		return nil, err
	}
	lines[job.Line-1] = line
	if err := writeCrontab(job.Source, lines); err != nil {
		return nil, err
	}
	job.ID = jobID(job.Source, job.Line, line)
	return job, nil
}

// Delete 删除任务（整行移除；其备注行保留原样）
func (s *Service) Delete(id string) error {
	if !Available() {
		return ErrUnavailable
	}
	job, lines, _, ok := locateByID(id)
	if !ok {
		return fmt.Errorf(`%w: 任务不存在或文件已变更，请刷新后重试`, ErrNotFound)
	}
	lines = append(lines[:job.Line-1], lines[job.Line:]...)
	return writeCrontab(job.Source, lines)
}

// locateByID 按 ID 定位任务：来源路径取自 ID 前缀，逐行重算标识比对；
// 文件被外部修改导致错位时匹配失败并要求刷新列表
func locateByID(id string) (*CronJob, []string, string, bool) {
	idx := strings.Index(id, `:`)
	if idx <= 0 {
		return nil, nil, ``, false
	}
	sourcePath := id[:idx]
	for _, source := range Sources() {
		if source.Path != sourcePath || !source.Exists {
			continue
		}
		lines := readLines(source.Path)
		for i, raw := range lines {
			trimmed := strings.TrimSpace(raw)
			candidate := parseJobLine(source.Type, raw)
			if candidate == nil {
				continue
			}
			candidateID := jobID(source.Path, i+1, trimmed)
			if candidateID != id {
				continue
			}
			candidate.Source = source.Path
			candidate.Type = source.Type
			candidate.User = firstNonEmptyStr(candidate.User, source.User)
			candidate.Line = i + 1
			candidate.ID = candidateID
			return candidate, lines, source.Type, true
		}
		break
	}
	return nil, nil, ``, false
}
