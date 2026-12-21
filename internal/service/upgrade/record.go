// record.go 升级记录的写入与查询：升级关键动作落库（尽力而为，不阻断升级）。
//
// 记录点：下载升级包（downloadNow / DownloadLatest / 上传）、应用升级
// （RestartProcess / ApplyPendingAndRestart）、手动回滚（Rollback）、
// 看门狗自动回滚（落盘标记，启动时由 RecordPendingWatchRollback 补写）。
// 库不可用（单测 / 未初始化）时写入失败只告警，绝不影响升级主流程。
package upgrade

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"

	upgraderecord "cnb.cool/liumou178/GoPanel/internal/repository/upgraderecord"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// record 写入一条升级记录。fromVersion 取当前运行版本，toVersion 为目标版本
// （未知传空串）。
func (s *Service) record(params upgradedata.RecordParams) {
	s.init()
	rec := &upgradedata.UpgradeRecord{
		Channel:     s.Channel(),
		FromVersion: displayCurrentVersion(s.cfg),
		ToVersion:   params.ToVersion,
		Action:      params.Action,
		Source:      params.Source,
		Success:     params.Success,
		Message:     truncateRecordMessage(params.Message),
	}
	if err := upgraderecord.New().Add(rec); err != nil {
		// 单测 / 库未就绪时写入失败是常态：只留痕，不阻断升级动作
		logger.UpgradeWarn(`写入升级记录失败`,
			zap.String(`action`, params.Action), zap.String(`source`, params.Source), zap.Error(err))
	}
}

// Records 升级记录分页列表（升级页展示）。
func (s *Service) Records(params *upgradedata.UpgradeRecordListParams) (*upgradedata.UpgradeRecordListResult, error) {
	params.Normalize()
	rows, page, err := upgraderecord.New().List(params)
	if err != nil {
		return nil, err
	}
	res := &upgradedata.UpgradeRecordListResult{List: rows, Page: params.Page, Size: params.Size}
	if page != nil {
		res.Total = page.Total
	}
	return res, nil
}

// truncateRecordMessage 说明文案落库截断（列宽上限，按 rune 截避免切坏中文）。
func truncateRecordMessage(message string) string {
	runes := []rune(message)
	if len(runes) > upgradedata.MaxRecordMsgLen {
		return string(runes[:upgradedata.MaxRecordMsgLen])
	}
	return message
}

// pendingMetaState 待替换升级包的元数据（升级记录用）。
//
// 下载发生在旧进程、应用可能发生在下一个进程（systemctl restart 触发的
// 启动升级）：版本号与触发来源随待替换包持久化在配置目录，应用时回读补全
// 记录。文件随 ClearPending 一并清理；损坏 / 缺失按未知处理，不阻断升级。
type pendingMetaState struct {
	Version string `json:"version"`
	Source  string `json:"source"`
	At      int64  `json:"at"`
}

const pendingMetaFileName = `upgrade_pending.json`

// pendingMetaPath 待替换升级包元数据文件路径（配置目录内）。
func pendingMetaPath() string {
	return filepath.Join(configDirFn(), pendingMetaFileName)
}

// savePendingMeta 记录待替换升级包的版本与触发来源。
func (s *Service) savePendingMeta(version, source string) {
	state := pendingMetaState{Version: version, Source: source, At: time.Now().Unix()}
	if err := writeStateJSON(pendingMetaPath(), state); err != nil {
		logger.UpgradeWarn(`保存待替换升级包元数据失败（应用记录将缺少版本来源）`, zap.Error(err))
	}
}

// loadPendingMeta 读取待替换升级包元数据（缺失 / 损坏按未知处理）。
func loadPendingMeta() pendingMetaState {
	var state pendingMetaState
	if !readStateJSON(pendingMetaPath(), &state) {
		return pendingMetaState{}
	}
	return state
}

// clearPendingMeta 删除待替换升级包元数据（不存在不算错误）。
func clearPendingMeta() {
	_ = os.Remove(pendingMetaPath())
}

// writeStateJSON 写配置目录状态文件（目录不存在先创建，权限 0600）。
func writeStateJSON(path string, state any) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDirFn(), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// readStateJSON 读配置目录状态文件；缺失 / 损坏返回 false。
func readStateJSON(path string, state any) bool {
	raw, err := os.ReadFile(path) // #nosec G304 -- 路径由配置目录与固定文件名拼成
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, state) == nil
}

// recordApply 记录「应用升级」：重启时待替换包已被落盘替换，本次重启后生效。
// 元数据缺失（旧版本下载的包 / 手工放置的升级包）时按未知来源与版本记录。
//
// 启动应用路径发生在数据库初始化之前，写入会失败——此时保留元数据，
// 由 RecordPendingApply 在库就绪后补写；写成功才清理。
func (s *Service) recordApply() {
	meta := loadPendingMeta()
	source := meta.Source
	if !upgradedata.ValidRecordSource(source) {
		source = upgradedata.RecordSourceManual
	}
	message := `升级包已应用，重启生效`
	if strings.Compare(meta.Version, ``) != 0 {
		message = fmt.Sprintf(`升级包（v%s）已应用，重启生效`, meta.Version)
	}
	rec := &upgradedata.UpgradeRecord{
		Channel:     s.Channel(),
		FromVersion: displayCurrentVersion(s.cfg),
		ToVersion:   meta.Version,
		Action:      upgradedata.RecordActionApply,
		Source:      source,
		Success:     true,
		Created:     meta.At,
		Message:     truncateRecordMessage(message),
	}
	if err := upgraderecord.New().Add(rec); err != nil {
		// 库未就绪（启动应用路径）：保留元数据，库就绪后由 RecordPendingApply 补写
		logger.UpgradeWarn(`写入应用升级记录失败（保留标记待补写）`, zap.Error(err))
		return
	}
	clearPendingMeta()
}

// RecordPendingApply 补写「应用升级」记录（启动编排库就绪后调用）。
// 元数据存在即说明上次启动应用了升级包但记录未写入库（库未就绪），
// 这里补写并清理；无元数据时是空操作。
func RecordPendingApply() {
	meta := loadPendingMeta()
	if meta.At == 0 {
		return
	}
	source := meta.Source
	if !upgradedata.ValidRecordSource(source) {
		source = upgradedata.RecordSourceManual
	}
	message := `升级包已应用，重启生效`
	if strings.Compare(meta.Version, ``) != 0 {
		message = fmt.Sprintf(`升级包（v%s）已应用，重启生效`, meta.Version)
	}
	rec := &upgradedata.UpgradeRecord{
		Channel:     UpgradeSvc.Channel(),
		FromVersion: ``,
		ToVersion:   meta.Version,
		Action:      upgradedata.RecordActionApply,
		Source:      source,
		Success:     true,
		Created:     meta.At,
		Message:     truncateRecordMessage(message),
	}
	if err := upgraderecord.New().Add(rec); err != nil {
		logger.UpgradeWarn(`补写应用升级记录失败（保留标记下次重试）`, zap.Error(err))
		return
	}
	clearPendingMeta()
	logger.UpgradeInfo(`已补写应用升级记录`, zap.Int64(`at`, meta.At))
}

// RecordPendingWatchRollback 补写看门狗自动回滚记录（启动时调用，库就绪后）。
//
// 看门狗是独立进程：回滚动作本身只落盘标记（watch_rollback.json），由
// 本函数在任一版本下次启动、数据库就绪后补写入库；写库失败保留标记下次重试。
func RecordPendingWatchRollback() {
	state := loadWatchRollbackState()
	if state == nil {
		return
	}
	rec := &upgradedata.UpgradeRecord{
		Channel: UpgradeSvc.Channel(),
		Action:  upgradedata.RecordActionWatchRollback,
		Source:  upgradedata.RecordSourceWatchdog,
		Success: true,
		Created: state.At,
		Message: fmt.Sprintf(`升级后面板未在 %d 秒窗口内恢复响应（探测端口 %d），看门狗自动回滚到备份版本`,
			state.Window, state.Port),
	}
	if err := upgraderecord.New().Add(rec); err != nil {
		logger.UpgradeWarn(`补写看门狗回滚记录失败（保留标记下次重试）`, zap.Error(err))
		return
	}
	_ = os.Remove(watchRollbackMarkerPath())
	logger.UpgradeInfo(`已补写看门狗自动回滚记录`, zap.Int64(`at`, state.At))
}
