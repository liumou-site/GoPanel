package server

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/config"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/service/imageexport"
	operationlogsvc "cnb.cool/liumou178/GoPanel/internal/service/operationlog"
)

// bootBackgroundLoops 启动面板的周期后台循环。
//
// 测试环境跳过：这些循环会起常驻 goroutine，既干扰单测隔离，也会让
// goleak 在测试收尾时报残留。
func bootBackgroundLoops(cfg *config.Config) {
	if strings.EqualFold(cfg.Sys.Env, `test`) {
		return
	}
	bootBackupCenter()
	// 镜像导出归档过期清理：默认保留 24 小时，每 10 分钟扫描一次
	imageexport.StartCleaner()
	// Docker 概览：动态数据每分钟后台刷新，GET 接口只读内存缓存
	containersvc.Svc.StartRefreshLoop()
	// 镜像仓库凭据定时检测：默认关闭，开关与周期由镜像仓库页面保存；
	// 启动后延迟一轮执行，检测结果复用列表里的 status / message。
	containersvc.GlobalRegistryCheckScheduler.Start()
	// 操作日志按默认保留天数定期清理（启动后先跑一轮，此后每天一次）
	go func() {
		operationlogsvc.Svc().PurgeDefault()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			operationlogsvc.Svc().PurgeDefault()
		}
	}()
}
