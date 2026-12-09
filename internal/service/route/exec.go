// exec.go 路由管理域的命令执行与错误定义。
//
// 路由读写全部经 iproute2（`ip`）完成：命令直接在本机执行（面板以二进制
// 宿主机安装），与防火墙 / 端口转发同源，权限要求也一致（root 或 CAP_NET_ADMIN）。
package route

import (
	"errors"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// defaultTimeout 单条命令执行超时（路由操作均为轻量命令）。
const defaultTimeout = 15 * time.Second

// 域内错误哨兵（handler 据此映射 HTTP 状态码）。
var (
	// ErrNotAvailable 当前环境没有 ip 命令（未安装 iproute2）
	ErrNotAvailable = errors.New(`当前环境未检测到 ip 命令（iproute2），无法管理路由`)
	// ErrPermission 权限不足，无法修改路由
	ErrPermission = errors.New(`权限不足，无法修改系统路由`)
	// ErrReadOnly 只能查看，不能修改（缺少 CAP_NET_ADMIN）
	ErrReadOnly = errors.New(`权限不足，只能查看路由，无法修改`)
	// ErrInvalidInput 入参不合法
	ErrInvalidInput = errors.New(`参数不合法`)
	// ErrUnsupported 当前环境不支持该操作
	ErrUnsupported = errors.New(`当前环境不支持该操作`)
)

// runExec 实际执行命令（包级变量为写操作留测试缝）。
var runExec = gcsexec.Run

// CommandResult 命令执行结果。
type CommandResult struct {
	Stdout   string // 合并后的标准输出与标准错误（gcs 不区分两者）
	ExitCode int    // 退出码：0 成功；>0 命令非零退出；-1 超时/启动失败
}

// Runner 命令执行上下文。
type Runner struct {
	Timeout time.Duration // 单条命令执行超时
}

// NewRunner 构建执行器。
func NewRunner() *Runner { return &Runner{Timeout: defaultTimeout} }

// Run 执行命令并返回结果（非零退出码不视为执行错误，由调用方判断）。
func (r *Runner) Run(name string, args ...string) (*CommandResult, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := runExec(int(timeout/time.Second), name, args...)
	result := &CommandResult{Stdout: res.Output, ExitCode: res.ExitCode}
	if res.Err == nil {
		return result, nil
	}
	if res.ExitCode > 0 {
		return result, nil
	}
	if gcsexec.IsNotFound(res) {
		return result, ErrNotAvailable
	}
	if gcsexec.IsTimeout(res) {
		return result, errors.New(`路由命令执行超时`)
	}
	return result, res.Err
}

// Output 执行命令并返回去空白输出（退出码非零返回错误）。
func (r *Runner) Output(name string, args ...string) (string, error) {
	result, err := r.Run(name, args...)
	if err != nil {
		return ``, err
	}
	if result.ExitCode != 0 {
		return ``, commandError(result)
	}
	return strings.TrimSpace(result.Stdout), nil
}

// RunLogged 执行写操作命令并记录原始回显；启动失败或非零退出都返回错误。
func (r *Runner) RunLogged(msg, name string, args ...string) (*CommandResult, error) {
	result, err := r.Run(name, args...)
	fields := []zap.Field{
		zap.String(`command`, strings.Join(append([]string{name}, args...), ` `)),
		zap.Int(`exit_code`, result.ExitCode),
		zap.String(`output`, truncateOutput(strings.TrimSpace(result.Stdout))),
	}
	if err != nil {
		logger.Warn(msg, append(fields, zap.Error(err))...)
		return result, err
	}
	if result.ExitCode != 0 {
		failure := commandError(result)
		logger.Warn(msg, append(fields, zap.Error(failure))...)
		return result, failure
	}
	logger.Info(msg, fields...)
	return result, nil
}

// Exists 判断可执行文件是否存在（能启动即视为存在）。
func (r *Runner) Exists(name string) bool {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := runExec(int(timeout/time.Second), name)
	if res.Err == nil || res.ExitCode > 0 {
		return true
	}
	return !gcsexec.IsNotFound(res)
}

// commandError 把命令失败结果转换为携带原始输出的错误。
func commandError(result *CommandResult) error {
	msg := strings.TrimSpace(result.Stdout)
	if strings.Compare(msg, ``) == 0 {
		msg = `命令执行失败`
	}
	return errors.New(msg)
}

// truncateOutput 截断过长的命令回显（日志可读性）。
func truncateOutput(s string) string {
	const limit = 2048
	if len(s) <= limit {
		return s
	}
	return s[:limit] + `…(截断)`
}
