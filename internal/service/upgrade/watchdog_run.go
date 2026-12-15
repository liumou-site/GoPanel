// watchdog_run.go 看门狗的运行循环与回滚标记：窗口内监控面板健康，
// 超时自动互换备份并重启；回滚动作先落盘标记，审计记录由面板下次启动补写。
// 从 watchdog.go 拆出（单文件行数约束），派生逻辑仍在 watchdog.go。
package upgrade

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// installPathOverride 看门狗子进程的回滚目标（安装路径，经环境变量注入）。
// 空串表示非看门狗模式，rollbackSwap 回退 ExecutablePath()（面板内回滚）。
var installPathOverride string

// watchRollbackState 看门狗自动回滚标记（持久化于配置目录）。
//
// 看门狗进程独立于面板数据库：回滚动作先落盘标记，任一版本下次启动、
// 数据库就绪后由 RecordPendingWatchRollback 补写升级记录（record.go）。
type watchRollbackState struct {
	At     int64 `json:"at"`             // 回滚时间（Unix 秒）
	Window int   `json:"window_seconds"` // 健康窗口（秒）
	Port   int   `json:"port"`           // 探测端口
}

const watchRollbackMarkerFile = `watch_rollback.json`

// watchRollbackMarkerPath 看门狗回滚标记文件路径（配置目录内）。
func watchRollbackMarkerPath() string {
	return filepath.Join(configDirFn(), watchRollbackMarkerFile)
}

// saveWatchRollbackState 落盘回滚标记；失败只影响审计记录补写，不影响回滚本身。
func saveWatchRollbackState(state watchRollbackState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDirFn(), 0o750); err != nil {
		return err
	}
	return os.WriteFile(watchRollbackMarkerPath(), raw, 0o600)
}

// loadWatchRollbackState 读取回滚标记；缺失 / 损坏返回 nil。
func loadWatchRollbackState() *watchRollbackState {
	raw, err := os.ReadFile(watchRollbackMarkerPath()) // #nosec G304 -- 路径由配置目录与固定文件名拼成
	if err != nil {
		return nil
	}
	var state watchRollbackState
	if json.Unmarshal(raw, &state) != nil {
		return nil
	}
	return &state
}

// runWatchLoop 看门狗主循环：窗口内轮询面板健康；恢复则退出，超时则回滚。
func runWatchLoop() int {
	window := watchWindowSeconds()
	port := resolveWatchPort()
	logger.ServiceInfo(`升级看门狗已启动：监控面板健康状态`,
		zap.Int(`port`, port), zap.Int(`window_seconds`, window), zap.String(`exe`, ExecutablePath()))
	deadline := time.Now().Add(time.Duration(window) * time.Second)
	for {
		if probeHealthy(port) {
			logger.ServiceInfo(`升级后健康检查通过，看门狗正常退出`)
			return 0
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(watchProbeInterval)
	}
	logger.ServiceWarn(`面板未在窗口内恢复响应，自动回滚到备份版本`,
		zap.Int(`window_seconds`, window), zap.Int(`port`, port))
	if err := RollbackBinarySwap(); err != nil {
		logger.ServiceError(`看门狗自动回滚失败，请人工到升级页回滚`, zap.Error(err))
		return 1
	}
	logger.ServiceInfo(`已回滚到备份版本，重启服务`, zap.String(`unit`, watchServiceUnit))
	// 回滚标记落盘：审计记录由面板下次启动、数据库就绪后补写（record.go）
	if err := saveWatchRollbackState(watchRollbackState{At: time.Now().Unix(), Window: window, Port: port}); err != nil {
		logger.ServiceWarn(`保存看门狗回滚标记失败（本次回滚可能缺少审计记录）`, zap.Error(err))
	}
	// restart 客户端可能被 cgroup 清理打断：互换在磁盘上已完成，
	// systemd 的 Restart 策略仍会按互换后的旧二进制拉起服务
	if err := exec.Command(`systemctl`, `restart`, watchServiceUnit).Run(); err != nil { // #nosec G204 -- 固定常量参数
		logger.ServiceWarn(`systemctl 重启失败（Restart 策略仍会拉起互换后的旧版本）`, zap.Error(err))
	}
	return 0
}
