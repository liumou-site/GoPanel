// service_diagnostic.go 系统服务失败原因展示：直接读取 systemctl / journalctl 输出。
//
// glsm 的 Status/Start 只返回命令退出状态，不保留 systemctl 的文本输出；
// 服务启动失败时用户只能看到 "exit status 1/3"，看不到 failed 原因和进程日志。
// 这里绕开封装执行只读命令，把状态、Result 与最近日志原样打印出来，
// 且所有命令都带超时，避免排障命令本身卡住。
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// serviceCommandTimeout 单条诊断命令的超时（只读，正常几十毫秒返回）
const serviceCommandTimeout = 5 * time.Second

// runServiceCommandOutput 执行 systemctl / journalctl 并返回合并输出。
// 即使命令以非零码退出也保留输出：systemctl status 对未运行服务返回 3，
// 但这段文本正是用户需要的状态与失败原因。
func runServiceCommandOutput(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serviceCommandTimeout)
	defer cancel()
	// #nosec G204 -- name 仅限调用方写死的 systemctl / journalctl，无外部输入
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf("执行 %s 超时（%s）", name, serviceCommandTimeout)
	}
	return string(out), err
}

// emitCommandOutput 输出命令结果；空输出时返回 false，便于调用方补提示。
func emitCommandOutput(out string, w io.Writer) bool {
	out = strings.TrimRight(out, "\n")
	if strings.Compare(strings.TrimSpace(out), "") == 0 {
		return false
	}
	_, _ = fmt.Fprintln(w, out)
	return true
}

// printServiceDiagnostics 打印服务状态与最近日志，用于启动 / 重启失败后的原因展示。
func printServiceDiagnostics(action string) {
	_, _ = fmt.Fprintln(os.Stderr, "\n失败原因：")
	statusOut, statusErr := runServiceCommandOutput(
		"systemctl", "status", serviceName, "--no-pager", "-l",
	)
	printed := emitCommandOutput(statusOut, os.Stderr)
	if !printed {
		if statusErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "读取 systemctl status 失败: %v\n", statusErr)
		} else {
			_, _ = fmt.Fprintln(os.Stderr, "systemctl status 未返回内容")
		}
	} else if statusErr != nil {
		_, _ = fmt.Fprintln(os.Stderr, "（systemctl status 对未运行 / 启动失败的服务通常返回 3，状态文本已在上方展示）")
	}

	printServiceLogs()
	_, _ = fmt.Fprintf(os.Stderr, "服务操作：%s；如需完整日志请执行 journalctl -u %s -n 100 --no-pager\n", action, serviceName)
}

// printServiceLogs 打印最近 40 行 systemd 日志；命令缺失或没有日志时给出替代命令。
func printServiceLogs() {
	_, _ = fmt.Fprintln(os.Stderr, "\n最近服务日志：")
	logOut, logErr := runServiceCommandOutput(
		"journalctl", "-u", serviceName, "-n", "40", "--no-pager", "--no-hostname",
	)
	if !emitCommandOutput(logOut, os.Stderr) {
		if logErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "读取 journalctl 失败: %v\n", logErr)
		}
		_, _ = fmt.Fprintf(os.Stderr, "可手动查看：journalctl -u %s -n 50 --no-pager\n", serviceName)
	} else if logErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "（journalctl 退出码非 0：%v）\n", logErr)
	}
}

// serviceStatusOutput 输出 systemctl status，并把「未运行（退出码 3）」保留为可读状态。
// 返回码沿用 systemctl：0=运行中，3=未运行/失败，其它=命令执行异常。
func serviceStatusOutput() int {
	out, err := runServiceCommandOutput("systemctl", "status", serviceName, "--no-pager", "-l")
	if !emitCommandOutput(out, os.Stdout) {
		if err == nil {
			_, _ = fmt.Fprintln(os.Stderr, "systemctl status 未返回内容")
			return 1
		}
		_, _ = fmt.Fprintf(os.Stderr, "读取服务状态失败: %v\n", err)
		return 1
	}
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	_, _ = fmt.Fprintf(os.Stderr, "读取服务状态失败: %v\n", err)
	return 1
}
