// datashare_boot.go 安装统计数据的上报装配（面板形态启动编排的一个环节）。
//
// 单独成文件的原因与 statistics_site.go 同源：main.go 的启动编排有行数上限
// （.golangci.yml funlen / tool/checkline 的 300 行），上报装配是**一段可独立
// 阅读的逻辑**（注入构建期事实 → 起上报循环 → 给商店接上排序数据源），
// 抽出来后主线只留一行调用。
package app

import (
	"go.uber.org/zap"

	"cnb.cool/liumou178/GoPanel/internal/bootstrap"
	"cnb.cool/liumou178/GoPanel/internal/config"
	logger "cnb.cool/liumou178/GoPanel/internal/log"
	"cnb.cool/liumou178/GoPanel/internal/service/datashare"
	storeSvc "cnb.cool/liumou178/GoPanel/internal/service/store"
)

// bootDataShare 启动安装统计数据上报，并给应用商店接上「安装次数」数据源。
//
// 只上报版本 / 更新通道 / 系统架构 / 发行包 / 已安装应用清单，不含站点域名、
// 访问日志、配置内容；统计端不可达只记录状态（设置页可见），不影响面板任何功能。
// ⚠️ 必须在数据库迁移之后调用：应用清单来自 store_installed 表。
func bootDataShare(cfg *config.Config) {
	// 构建期事实由装配层注入：避免 bootstrap ↔ upgrade ↔ datashare 的循环依赖
	// （upgrade 的「重启生效」链路要上报升级事件，bootstrap 又依赖 upgrade）。
	datashare.SetBuildInfo(datashareBuildInfo())
	datashare.Bootstrap(cfg.Statistics.RemoteURL, nil)
	logger.Info(`安装数据共享已启动（版本 / 架构 / 已安装应用清单，可在系统设置关闭）`,
		zap.String(`remote`, datashare.RemoteURL()))
	// 商店的安装次数排行要问统计端：面板一律查数据共享设置里的地址
	// （未配置时就是进程配置的默认地址）。统计端已是独立二进制，
	// 不存在「面板进程自己就是统计端」的形态。
	storeSvc.SetStatsRemote(func() string {
		return datashare.RemoteURL()
	})
}

// reportInstallStatus 安装期一次性上报安装状态（-install 服务注册成功后调用）。
//
// 只发设备 ID + install 事件 + 版本事实（不带应用清单，安装期数据库尚未就绪），
// 异步 + 5 秒超时——统计端不可达不能拖住安装命令；失败只写 service.log。
// 地址取进程配置 [statistics].remote_url（配置读不到回落 datashare 内置默认值）。
func reportInstallStatus() {
	remote := ``
	if cfg, err := config.Load(resolveConfigFile("")); err == nil && cfg != nil {
		remote = cfg.Statistics.RemoteURL
	}
	datashare.ReportInstall(remote, datashareBuildInfo())
}

// datashareBuildInfo 组装上报给统计端的构建期事实。
// 版本号统一使用实际版本（开发线流水线注入的分支名回退到版本锚点），
// 避免统计端版本分布出现 master / feature 等分支名。
func datashareBuildInfo() datashare.BuildInfo {
	return datashare.BuildInfo{
		Version: bootstrap.DisplayVersion(),
		Channel: bootstrap.Channel(),
		Package: bootstrap.Package(),
	}
}
