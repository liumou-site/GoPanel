package lxcapi

// create_start.go 启动确认：创建完成不等于可用。
//
// 旧流程用 `lxc-start -d` 后立即返回成功，容器若在几秒内退出（配置错误、
// init 缺失、网卡起不来），面板仍显示“已启动”。这里改成 PVE 的做法：
// 启动后轮询状态直到 RUNNING，再留出观察窗口确认没有“起完就退”，失败时
// 附带 LXC 启动日志尾部，便于直接定位原因。

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 启动确认相关时间参数。
const (
	startPollInterval = 500 * time.Millisecond
	startWaitBudget   = 60 * time.Second
	startSettleWindow = 5 * time.Second
	ipWaitBudget      = 20 * time.Second
	logTailLines      = 30
)

// StartReport 启动确认结果。
type StartReport struct {
	Started  bool     `json:"started"`
	State    string   `json:"state"`
	PID      int      `json:"pid,omitempty"`
	IPs      []string `json:"ips,omitempty"`
	Error    string   `json:"error,omitempty"`
	LogTail  string   `json:"log_tail,omitempty"`
	Duration int64    `json:"duration_ms"`
}

// startLogPath 每个容器独立的启动日志，避免与宿主 syslog 混在一起。
func startLogPath(name string) string {
	return filepath.Join(lxcPath(), name, `start.log`)
}

// startAndVerify 启动容器并确认其真正进入 RUNNING。
func startAndVerify(ctx context.Context, name string) StartReport {
	begin := time.Now()
	logPath := startLogPath(name)
	args := []string{`-n`, name, `-d`, `--logfile`, logPath, `--logpriority`, `INFO`}
	if _, err := runLXC(ctx, `start`, args...); err != nil {
		return failureReport(name, err.Error(), begin)
	}
	if state, _, _, _ := containerState(name); strings.Compare(state, `running`) == 0 {
		return settleReport(ctx, name, begin)
	}
	// 前 60 秒内等待 RUNNING：download 模板的容器首次启动可能要拉起 init。
	deadline := time.Now().Add(startWaitBudget)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return failureReport(name, `等待容器进入 RUNNING 超时: `+ctx.Err().Error(), begin)
		case <-time.After(startPollInterval):
		}
		state, running, _, pid := containerState(name)
		if running {
			report := settleReport(ctx, name, begin)
			if report.PID == 0 {
				report.PID = pid
			}
			return report
		}
		if strings.Compare(state, `exited`) == 0 {
			return failureReport(name, `容器启动后立即退出（state=exited）`, begin)
		}
	}
	return failureReport(name, `容器在 `+startWaitBudget.String()+` 内仍未进入 RUNNING`, begin)
}

// settleReport 观察窗口内确认容器没有立刻退出，并尽力取回 IP。
func settleReport(ctx context.Context, name string, begin time.Time) StartReport {
	time.Sleep(startSettleWindow)
	state, running, _, pid := containerState(name)
	if !running {
		return failureReport(name, `容器启动后 `+startSettleWindow.String()+` 内退出（state=`+state+`）`, begin)
	}
	return StartReport{
		Started:  true,
		State:    `running`,
		PID:      pid,
		IPs:      waitForIPs(ctx, name),
		Duration: time.Since(begin).Milliseconds(),
	}
}

// waitForIPs 轮询容器 IP；取不到不算失败（DHCP 可能尚未完成）。
func waitForIPs(ctx context.Context, name string) []string {
	deadline := time.Now().Add(ipWaitBudget)
	for time.Now().Before(deadline) {
		if ips := containerIPs(name); len(ips) > 0 {
			return ips
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
	return nil
}

func failureReport(name, reason string, begin time.Time) StartReport {
	state, _, _, pid := containerState(name)
	return StartReport{
		Started:  false,
		State:    state,
		PID:      pid,
		Error:    reason,
		LogTail:  readLogTail(startLogPath(name)),
		Duration: time.Since(begin).Milliseconds(),
	}
}

// readLogTail 读取启动日志尾部，供前端直接展示失败原因。
func readLogTail(path string) string {
	// #nosec G304 -- 路径由固定 LXC 目录与已校验容器名拼接。
	data, err := os.ReadFile(path)
	if err != nil {
		return ``
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > logTailLines {
		lines = lines[len(lines)-logTailLines:]
	}
	return strings.Join(lines, "\n")
}
