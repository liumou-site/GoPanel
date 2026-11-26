package server

import (
	"cnb.cool/liumou178/GoPanel/internal/config"
	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
)

// bootBackgroundLoops 启动面板的周期后台循环。
//
// 测试环境跳过：这些循环会起常驻 goroutine，既干扰单测隔离，也会让
// goleak 在测试收尾时报残留。
func bootBackgroundLoops(cfg *config.Config) {
	if cfg.Sys.Env == `test` {
		return
	}
	bootBackupCenter()
	// Docker 概览：动态数据每分钟后台刷新，GET 接口只读内存缓存
	containersvc.Svc.StartRefreshLoop()
}
