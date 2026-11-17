// snapshot.go 体检结果的跨重启快照。
//
// 为什么需要它：体检会 statfs 每个挂载点、问一次防火墙、读 journald 目录，
// 多主机形态下还要逐节点发 agent 请求。首页卡片只是「一眼健康度」，每次进首页
// 都重新采一轮既慢又没有意义——体检结论是分钟级变化的东西。
//
// 因此：首页默认读上一次结果（内存 → data/system-check.json），只有在从来没有
// 成功结果、或用户显式点「重新体检」时才真正采集。落盘位置与 data/gopanel.db
// 同级，重启后面板仍能立刻给出上次结论与完成时间。
package systemcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// snapshotPath 快照落盘位置（相对面板工作目录，与 data/gopanel.db 同级）。
// 变量而非常量：单测可指向临时目录。
var snapshotPath = filepath.Join(`data`, `system-check.json`)

// snapshotVersion 文件格式版本：结构变化时递增，读到旧版本直接丢弃重采，
// 避免把不兼容的历史结构当成有效结果展示。
const snapshotVersion = 1

// snapshotFile 落盘结构（带版本号，便于将来兼容处理）。
type snapshotFile struct {
	Version int          `json:"version"`
	Summary *NodeSummary `json:"summary"`
}

// snapshotCache 进程内快照：首页会被反复加载，没必要每次都读盘。
// loaded 表示已尝试读过盘（读失败也算，避免每次请求都重试坏文件）。
var snapshotCache = struct {
	mu      sync.RWMutex
	loaded  bool
	summary *NodeSummary
}{}

// loadSnapshot 读取上一次体检结果；没有 / 损坏 / 版本不符时返回 nil。
func loadSnapshot() *NodeSummary {
	snapshotCache.mu.RLock()
	if snapshotCache.loaded {
		summary := snapshotCache.summary
		snapshotCache.mu.RUnlock()
		return summary
	}
	snapshotCache.mu.RUnlock()

	snapshotCache.mu.Lock()
	defer snapshotCache.mu.Unlock()
	if snapshotCache.loaded {
		return snapshotCache.summary
	}
	snapshotCache.loaded = true
	snapshotCache.summary = readSnapshotFile()
	return snapshotCache.summary
}

// readSnapshotFile 从磁盘读取快照（任何异常都当作「没有快照」）。
func readSnapshotFile() *NodeSummary {
	// #nosec G304 -- 路径固定为 data/system-check.json（单测可指向临时目录），不接受用户输入
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		return nil
	}
	var file snapshotFile
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.Warn(`体检快照解析失败，本次重新采集`, zap.String(`file`, snapshotPath), zap.Error(err))
		return nil
	}
	if file.Version != snapshotVersion || file.Summary == nil || file.Summary.Available == 0 {
		return nil
	}
	return file.Summary
}

// saveSnapshot 落盘上一次体检结果：写临时文件再 rename，避免半截文件被下次读到。
// 失败只记日志——首页展示缓存是增强项，不能因为写盘失败影响接口返回。
func saveSnapshot(summary *NodeSummary) {
	if summary == nil || summary.Available == 0 {
		// 一台都没采到时不落盘：否则刚恢复的节点要等用户手动刷新才会出现
		return
	}
	raw, err := json.Marshal(snapshotFile{Version: snapshotVersion, Summary: summary})
	if err != nil {
		logger.Warn(`体检快照序列化失败`, zap.Error(err))
		return
	}
	setSnapshotCache(summary)
	if err := writeSnapshotFile(raw); err != nil {
		logger.Warn(`体检快照写入失败`, zap.String(`file`, snapshotPath), zap.Error(err))
	}
}

// writeSnapshotFile 原子写入（同目录临时文件 → rename）。
func writeSnapshotFile(raw []byte) error {
	dir := filepath.Dir(snapshotPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, `.system-check-*.json`)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, snapshotPath); err != nil {
		cleanup()
		return err
	}
	return nil
}

// setSnapshotCache 更新进程内快照（写盘成功后调用，保证本进程立即看到新结果）。
func setSnapshotCache(summary *NodeSummary) {
	snapshotCache.mu.Lock()
	defer snapshotCache.mu.Unlock()
	snapshotCache.loaded = true
	snapshotCache.summary = summary
}

// resetSnapshot 清空进程内快照并重新指向指定文件（单测用）。
func resetSnapshot(path string) {
	snapshotCache.mu.Lock()
	defer snapshotCache.mu.Unlock()
	snapshotCache.loaded = false
	snapshotCache.summary = nil
	snapshotPath = path
}

// SetSnapshotPathForTest 把快照指向临时文件（仅单测使用）。
//
// 导出是因为跨包测试（dashboard / handler）也会走首页取数逻辑，
// 不能把真实 data/system-check.json 写进它们的包目录。
func SetSnapshotPathForTest(path string) { resetSnapshot(path) }
