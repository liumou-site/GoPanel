package firewall

import (
	"errors"
	"os"
	"strings"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"

	"go.uber.org/zap"
)

// 默认执行超时（防火墙命令均为轻量操作，超时即视为异常）
const defaultTimeout = 15 * time.Second

// ErrNotAvailable 当前环境无可用防火墙实现
var ErrNotAvailable = errors.New(`当前环境未检测到可用的防火墙`)

// ErrUnsupported 当前实现不支持该操作
var ErrUnsupported = errors.New(`当前防火墙实现不支持该操作`)

// ErrPermission 权限不足（非 root / 缺 CAP_NET_ADMIN）
var ErrPermission = errors.New(`权限不足，无法执行防火墙命令`)

// ErrReadOnly 只能读、不能改（有读权限但缺 CAP_NET_ADMIN）
var ErrReadOnly = errors.New(`权限不足，只能查看防火墙规则，无法修改`)

// ErrInvalidRuleID 规则标识缺失或非法
var ErrInvalidRuleID = errors.New(`规则标识缺失`)

// ErrNoSavedRules 未找到可加载的已保存规则（开启 / 重启防火墙依赖它）
var ErrNoSavedRules = errors.New(`未找到可用的已保存规则（需 iptables-persistent / iptables-services，且此前保存过规则）`)

// ErrPersistFailed 规则已下发但未能写入持久化配置（重启后会丢失）
var ErrPersistFailed = errors.New(`规则已生效，但写入持久化配置失败（缺 iptables-persistent / iptables-services），重启后会丢失`)

// runExec 实际执行命令。
//
// 抽成包级变量是给启停 / 改规则这类写操作留测试缝：断言下发的命令、
// 以及「退出码非零必须报错」，否则「命令失败却提示操作成功」只能靠线上复现。
var runExec = gcsexec.Run

// Runner 命令执行上下文（二进制宿主机安装：命令直接在本机执行）。
type Runner struct {
	Timeout time.Duration // 单条命令执行超时
}

// NewRunner 构建执行器。
func NewRunner() *Runner {
	return &Runner{Timeout: defaultTimeout}
}

// CommandResult 命令执行结果
type CommandResult struct {
	Stdout   string // 合并后的标准输出与标准错误（gcs 不区分两者）
	Stderr   string // 保留字段，恒为空（错误信息已并入 Stdout）
	ExitCode int    // 退出码：0 成功；>0 命令非零退出；-1 超时/启动失败；命令不存在时为 0 且 Err 非空
}

// Run 执行命令并返回结果（不因非零退出码返回 error，由调用方按需判断）
func (r *Runner) Run(name string, args ...string) (*CommandResult, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := runExec(int(timeout/time.Second), name, args...)
	result := &CommandResult{Stdout: res.Output, ExitCode: res.ExitCode}
	if res.Err != nil {
		if res.ExitCode > 0 {
			// 非零退出码：与原语义一致，不作为错误返回（探测类命令常以非零退出表示「未命中」）
			return result, nil
		}
		if gcsexec.IsNotFound(res) {
			return result, ErrNotAvailable
		}
		if gcsexec.IsTimeout(res) {
			return result, errors.New(`防火墙命令执行超时`)
		}
		return result, res.Err
	}
	return result, nil
}

// Output 执行命令并返回去除首尾空白的标准输出（退出码非零时返回错误）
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

// RunLogged 执行命令并记录命令原始回显；启动失败或退出码非零都返回错误
// （错误信息即命令原始输出）。
//
// 与 Run 的分工：Run 把「非零退出」交给调用方判断（探测类命令靠非零表示未命中），
// 写操作（启停、改规则）必须用 RunLogged——既保证命令失败不会被当成成功，
// 也保证日志里一定留有原始回显，用于定位「面板报操作成功但实际没生效」。
func (r *Runner) RunLogged(msg, name string, args ...string) (*CommandResult, error) {
	result, err := r.Run(name, args...)
	fields := []zap.Field{
		zap.String(`command`, commandLine(name, args...)),
		zap.Int(`exit_code`, result.ExitCode),
		zap.String(`output`, truncateFirewallOutput(strings.TrimSpace(result.Stdout))),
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

// commandLine 还原可读的命令行（仅用于日志）
func commandLine(name string, args ...string) string {
	return strings.Join(append([]string{name}, args...), ` `)
}

// Exists 判断可执行文件是否存在。
// 探测方式：直接启动命令（无参数），命令能够启动即视为存在——
// 等价于原先 `sh -c command -v` 的「命令可解析」语义，且不依赖 shell。
func (r *Runner) Exists(name string) bool {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	res := runExec(int(timeout/time.Second), name)
	if res.Err == nil || res.ExitCode > 0 {
		return true // 命令已启动（即使非零退出，也是「存在」）
	}
	return !gcsexec.IsNotFound(res)
}

// FileExists 判断路径是否存在于本机
func (r *Runner) FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// commandError 把命令失败结果转换为携带 stderr 的错误信息
func commandError(result *CommandResult) error {
	msg := strings.TrimSpace(result.Stderr)
	if strings.Compare(msg, ``) == 0 {
		msg = strings.TrimSpace(result.Stdout)
	}
	if strings.Compare(msg, ``) == 0 {
		msg = `命令执行失败`
	}
	return errors.New(msg)
}

// warnCommand 记录防火墙命令执行失败（退出码非零或执行错误，输出一并记录便于定位）。
// 供「错误本身不影响主流程」的重载/生效类操作使用。
func warnCommand(msg string, result *CommandResult, err error) {
	logger.Warn(msg, zap.String(`output`, truncateFirewallOutput(result.Stdout)), zap.Error(err))
}

// truncateFirewallOutput 限制日志中携带的命令输出长度（保留末尾，报错信息通常在尾部）
func truncateFirewallOutput(out string) string {
	const maxLen = 2048
	if len(out) <= maxLen {
		return out
	}
	return `…（输出过长，前略）` + out[len(out)-maxLen:]
}
