// boot.go 上报器的装配入口（启动编排调用一行即可）。
//
// 单独成文件的原因：装配顺序有讲究 —— 必须在数据库迁移之后（要读已安装应用表）、
// 且失败不得影响启动（统计端是外部服务，它不可用与面板能不能用无关）。
package datashare

import (
	"context"
	"strings"
	"time"

	statdata "cnb.cool/liumou178/GoPanel/internal/model/statistics"

	logger "cnb.cool/liumou178/GoPanel/internal/log"

	"go.uber.org/zap"
)

// Bootstrap 初始化并（在数据共享开启时）启动上报循环。
//
// remote 为进程配置里的默认上报地址；用户设置页保存过的地址优先。
// 返回上报器单例（供 handler 查询状态 / 立即上报）。
func Bootstrap(remote string, apps AppSourceFunc) *Reporter {
	reporter := Init(remote, apps)
	status := reporter.Status()
	if !status.Share {
		logger.Info(`数据共享已关闭：不上报任何安装统计`)
		return reporter
	}
	if strings.Compare(status.InstallID, ``) == 0 {
		// 安装 ID 落盘失败：宁可不报，也不要每次启动都造一个新身份（排行会变噪声）
		logger.Warn(`安装 ID 无法生成或写入，跳过安装统计上报`)
		return reporter
	}
	reporter.Start()
	logger.Info(`安装统计上报已启动`,
		zap.String(`remote`, status.RemoteURL),
		zap.String(`install_id`, maskInstallID(status.InstallID)),
		zap.Duration(`interval`, Interval),
	)
	return reporter
}

// reportUpgradeTimeout 升级事件上报的超时上限（同步执行，给统计端留裕量
// 的同时不让升级重启等太久）。
const reportUpgradeTimeout = 5 * time.Second

// ReportUpgrade 升级完成后主动上报一次（让「升级次数」当天就可见）。
// 由升级链路在替换程序 / 重启前调用；失败只留痕，不阻断升级。
//
// ⚠️ 必须同步执行：调用方随后会 syscall.Exec 替换进程映像，异步 goroutine
// 会被 exec 直接掐断，升级事件大概率丢失（统计端升级次数不涨的根因）。
func ReportUpgrade() {
	if Svc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), reportUpgradeTimeout)
	defer cancel()
	if Svc.ReportNow(ctx, statdata.EventUpgrade) {
		return
	}
	logger.Debug(`升级事件上报未成功（不影响升级）`)
}

// maskInstallID 日志里只留前 8 位（安装 ID 不是密钥，但也没必要整条打出来）。
func maskInstallID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8] + `…`
}
