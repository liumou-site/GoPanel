package aiassistant

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	aidata "cnb.cool/liumou178/GoPanel/internal/model/aiassistant"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	"cnb.cool/liumou178/GoPanel/internal/service/operationlog"
)

const (
	defaultExecTimeout = 30
	maxExecTimeout     = 60
	maxExecOutput      = 32 << 10
	maxConcurrentExec  = 2
)

// execSlots 命令执行并发上限（gcsexec 本身全局串行，这里再挡一层排队洪泛）。
var execSlots = make(chan struct{}, maxConcurrentExec)

// AuditMeta 审计所需的请求上下文（由 handler 填充，service 不直接依赖 gin）。
type AuditMeta struct {
	Method    string
	Path      string
	IP        string
	UserAgent string
	RequestID string
}

// auditParams 一次审计的输入（收成结构体，控制函数参数数量）。
type auditParams struct {
	userID  string
	request *aidata.ExecuteCommandRequest
	meta    AuditMeta
	result  *aidata.ExecResult
	start   time.Time
	auto    bool // 直控模式（跳过逐条审批）下执行，审计分类单独区分
}

// Execute 校验审批凭证后受控执行一条命令，并写操作审计。
// 无论成功、拦截、失败都会留痕；凭证一次性，执行后即失效。
func (s *Service) Execute(userID string, req *aidata.ExecuteCommandRequest, meta AuditMeta) (*aidata.ExecResult, error) {
	if req == nil || strings.Compare(strings.TrimSpace(req.ApprovalID), ``) == 0 {
		return nil, fmt.Errorf(`%w：缺少审批凭证`, ErrInvalidInput)
	}
	if err := consumeApproval(userID, req.ApprovalID, req.Cmd, req.Cwd); err != nil {
		return nil, fmt.Errorf(`%w：%v`, ErrInvalidInput, err)
	}
	return s.runGuarded(userID, req, meta, false), nil
}

// ExecuteDirect 直控模式：跳过前端逐条审批，直接受控执行一条命令。
// 仍需消费审批凭证（防同一命令重复执行），危险命令守卫、超时与审计照常生效；
// 是否允许由「AI 数据工具权限」里的 direct_action_enabled 决定（见 tools_settings.go）。
func (s *Service) ExecuteDirect(userID string, req *aidata.ExecuteCommandRequest, meta AuditMeta) *aidata.ExecResult {
	if req == nil {
		result := &aidata.ExecResult{Blocked: true, Message: `缺少执行请求`}
		return result
	}
	if err := consumeApproval(userID, req.ApprovalID, req.Cmd, req.Cwd); err != nil {
		return &aidata.ExecResult{OK: false, ExitCode: -1,
			Blocked: true, Message: `审批凭证无效，命令未执行`}
	}
	return s.runGuarded(userID, req, meta, true)
}

// runGuarded 守卫 + 受控执行 + 审计（审批流与直控流共用的执行内核）。
func (s *Service) runGuarded(userID string, req *aidata.ExecuteCommandRequest, meta AuditMeta, auto bool) *aidata.ExecResult {
	start := time.Now()
	result := &aidata.ExecResult{OK: false, Output: ``, ExitCode: -1}
	audit := func() {
		s.audit(auditParams{
			userID: userID, request: req, meta: meta,
			result: result, start: start, auto: auto,
		})
	}
	if blocked, reason := GuardCommand(req.Cmd); blocked {
		result.Blocked, result.Message = true, reason
		audit()
		return result
	}
	if reason := validateCwd(req.Cwd); strings.Compare(reason, ``) != 0 {
		result.Blocked, result.Message = true, reason
		audit()
		return result
	}
	select {
	case execSlots <- struct{}{}:
		defer func() { <-execSlots }()
	default:
		result.Message = `同时执行的命令过多，请稍后重试`
		audit()
		return result
	}
	timeout := req.Timeout
	if timeout <= 0 || timeout > maxExecTimeout {
		timeout = defaultExecTimeout
	}
	res := gcsexec.RunScriptCtx(context.TODO(), timeout, gcsexec.ScriptSpec{Script: req.Cmd, Dir: req.Cwd})
	result.Output = truncate(res.Output, maxExecOutput)
	result.ExitCode = res.ExitCode
	result.OK = res.Err == nil && res.ExitCode == 0
	switch {
	case res.Err != nil:
		result.Message = `命令执行失败：` + res.Err.Error()
	case result.OK:
		result.Message = `命令执行成功`
	default:
		result.Message = fmt.Sprintf(`命令以退出码 %d 结束`, res.ExitCode)
	}
	audit()
	return result
}

// validateCwd 工作目录必须是不含控制字符的绝对路径且真实存在。
func validateCwd(cwd string) string {
	dir := strings.TrimSpace(cwd)
	if strings.Compare(dir, ``) == 0 {
		return ``
	}
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\n\r\x00") {
		return `工作目录必须是绝对路径且不能包含控制字符`
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return `工作目录不存在或不是目录`
	}
	return ``
}

// audit 写一条操作日志；只记命令摘要与结果，不记上下文全文与密钥。
// 直控模式（auto）使用独立 Action，便于审计里区分「用户逐条批准」与「助手自动执行」。
func (s *Service) audit(p auditParams) {
	status := `success`
	if p.result.Blocked {
		status = `blocked`
	} else if !p.result.OK {
		status = `failed`
	}
	action := `ai.command.execute`
	if p.auto {
		action = `ai.command.auto`
	}
	message := fmt.Sprintf(`[%s] %s → %s`, status,
		truncate(p.request.Cmd, 200), truncate(p.result.Message, 200))
	operationlog.Svc().Record(operationlog.Entry{
		Category: `write`, Action: action, UserID: p.userID,
		Method: p.meta.Method, Path: p.meta.Path, Status: 200, Message: message,
		IP: p.meta.IP, UserAgent: p.meta.UserAgent, RequestID: p.meta.RequestID,
		CostMs: time.Since(p.start).Milliseconds(),
	})
}
