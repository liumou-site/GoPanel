// svc.go 服务实例与请求体定义。
package crontab

import "strings"

// Service 系统定时任务管理服务。
type Service struct{}

// Svc 单例
var Svc = &Service{}

// CreateRequest 新增定时任务请求体（POST /cron/job）。
type CreateRequest struct {
	Type     string `json:"type"`     // 来源类型：user / system / cron_d
	Target   string `json:"target"`   // user 型=用户名；cron_d 型=/etc/cron.d 下的文件名；system 型忽略
	User     string `json:"user"`     // 执行用户（system / cron_d 必填；user 型即 target）
	Schedule string `json:"schedule"` // 调度表达式（5 段或 @ 形式）
	Command  string `json:"command"`  // 执行命令
	Remark   string `json:"remark"`   // 备注（创建时写入任务行上方注释）
	Enabled  *bool  `json:"enabled"`  // 是否启用（缺省 true）
}

// UpdateRequest 更新定时任务请求体（PUT /cron/job/{id}）。
type UpdateRequest struct {
	Schedule string `json:"schedule"` // 调度表达式
	Command  string `json:"command"`  // 执行命令
	User     string `json:"user"`     // 执行用户（system / cron_d 生效）
	Enabled  bool   `json:"enabled"`  // 是否启用
}

// validate 创建请求校验
func (r *CreateRequest) validate() error {
	switch r.Type {
	case SourceTypeUser:
		if strings.Compare(strings.TrimSpace(r.Target), ``) == 0 {
			return wrapInvalid(`必须指定所属用户`)
		}
	case SourceTypeSystem:
		if strings.Compare(strings.TrimSpace(r.User), ``) == 0 {
			return wrapInvalid(`系统级定时任务必须指定执行用户`)
		}
	case SourceTypeCronD:
		if strings.Compare(strings.TrimSpace(r.Target), ``) == 0 {
			return wrapInvalid(`必须指定 /etc/cron.d 下的文件名`)
		}
		if strings.Compare(strings.TrimSpace(r.User), ``) == 0 {
			return wrapInvalid(`系统级定时任务必须指定执行用户`)
		}
	default:
		return wrapInvalid(`未知的来源类型`)
	}
	if !validCronSchedule(r.Schedule) {
		return wrapInvalid(`调度表达式不合法（5 段 cron 或 @daily 等 @ 形式）`)
	}
	if strings.Compare(strings.TrimSpace(r.Command), ``) == 0 {
		return wrapInvalid(`执行命令不能为空`)
	}
	if strings.ContainsAny(r.Command, "\n\r") {
		return wrapInvalid(`执行命令不能包含换行`)
	}
	return nil
}

// validCronUserName 用户名校验（字母数字与 _ - .，与 /etc/passwd 约定一致）
func validCronUserName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 32 {
		return false
	}
	if strings.ContainsAny(name, `/.`) && (strings.Compare(name, `.`) == 0 || strings.Compare(name, `..`) == 0 || strings.HasPrefix(name, `.`)) {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return strings.Compare(name, `.`) != 0 && strings.Compare(name, `..`) != 0
}

// validCronFileName /etc/cron.d 文件名校验（cron 要求仅字母数字下划线连字符）
func validCronFileName(name string) bool {
	if strings.Compare(name, ``) == 0 || len(name) > 128 {
		return false
	}
	if strings.HasPrefix(name, `.`) {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}
