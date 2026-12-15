// upgrade.go 子节点侧的升级协议实现（受主节点管理的一侧）。
//
// 升级的实际执行完全复用面板自身的 internal/service/upgrade：
// 与「人在节点上点升级」以及命令行 `gopanel -upgrade` 是同一套实现、同一套进度状态机。
// 本文件只做两件事：如实回报状态、把下载放到后台并可选重启生效。
package nodeagent

import (
	"strings"
	"time"

	nodeagentdata "cnb.cool/liumou178/GoPanel/internal/model/nodeagent"
	upgradedata "cnb.cool/liumou178/GoPanel/internal/model/upgrade"
	upgradesvc "cnb.cool/liumou178/GoPanel/internal/service/upgrade"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"go.uber.org/zap"
)

// restartDelay 升级包就绪后到重启的等待时间。
// 给主节点与浏览器留出收响应、刷新列表的窗口；太短会让调用方看到连接被掐断。
const restartDelay = 3 * time.Second

// UpgradeStatus 本机升级状态（GET /api/agent/upgrade）。
//
// 每次调用都会真的查一次发布源（upgrade.Check 内部无缓存）：与状态探测分开，
// 由主节点按需触发（用户点「检查更新」），不会随 60 秒轮询反复打接口。
func (s *Service) UpgradeStatus() *nodeagentdata.UpgradeView {
	svc := upgradesvc.UpgradeSvc
	info := svc.Check()
	progress := svc.Progress()
	return &nodeagentdata.UpgradeView{
		CurrentVersion: info.CurrentVersion,
		LatestVersion:  info.LatestVersion,
		HasUpdate:      info.HasUpdate,
		Ignored:        info.Ignored,
		Upgradable:     info.HasUpdate && !info.Ignored && strings.Compare(info.Method, upgradesvc.MethodManual) != 0,
		Method:         info.Method,
		Message:        info.Message,
		Channel:        info.Channel,
		Restartable:    svc.Restartable(),
		Pending:        svc.HasPending(),
		Running:        progress.Active,
		CheckedAt:      info.CheckedAt,
	}
}

// StartUpgrade 受理升级指令（POST /api/agent/upgrade）。
//
// 只做「受理」，下载放到后台：升级包几十 MB、耗时数分钟，远超主节点单次节点调用的
// 超时预算；让接口阻塞在那里，调用方只会看到超时假象，还会误判成节点故障。
//
// 受理前先取一次状态：「已是最新」「已有任务在跑」「只能手工下载」都如实返回，
// 不重复下载、也不给调用方「已开始升级」的错觉。
func (s *Service) StartUpgrade(restart bool) *nodeagentdata.UpgradeView {
	status := s.UpgradeStatus()
	if status.Running || !status.Upgradable {
		return status
	}
	go runUpgrade(restart, status.LatestVersion)
	return status
}

// runUpgrade 后台执行「检查 → 下载 →（可选）重启生效」。
//
// 与命令行 GoPanel -upgrade 共用 CheckAndDownload：行为、进度状态机、日志口径一致，
// 不引入第二套升级实现。
func runUpgrade(restart bool, latest string) {
	svc := upgradesvc.UpgradeSvc
	info, enqueued, err := svc.CheckAndDownload(upgradedata.RecordSourceNode)
	switch {
	case err != nil:
		logger.UpgradeError(`节点升级下载失败`,
			zap.String(`latest`, latest), zap.String(`message`, info.Message), zap.Error(err))
		return
	case !enqueued:
		logger.UpgradeInfo(`节点无需升级`,
			zap.String(`current`, info.CurrentVersion), zap.String(`message`, info.Message))
		return
	}
	logger.UpgradeInfo(`节点升级包已就绪`,
		zap.String(`current`, info.CurrentVersion), zap.String(`latest`, info.LatestVersion),
		zap.Bool(`restart`, restart))
	if !restart {
		return
	}
	// 待替换包已落盘：重启即运行新版本（RestartProcess 内部先应用待替换文件）
	time.Sleep(restartDelay)
	if err := upgradesvc.RestartProcess(); err != nil {
		// 重启失败不是死局：升级包已就绪，下次重启自然生效
		logger.UpgradeError(`节点重启失败，升级包已就绪待下次重启生效`, zap.Error(err))
	}
}
