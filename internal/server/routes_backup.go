// routes_backup.go 备份中心的启动副作用（自 routes.go 拆出，控制单文件行数）。
package server

import backupsvc "cnb.cool/liumou178/GoPanel/internal/service/backup"

// bootBackupCenter 备份中心启动副作用：中断恢复 + 目录准备 + 内置账号 + 调度器。
// 独立成函数便于测试环境跳过（备份目录与调度器均不触碰真实运行状态）。
func bootBackupCenter() {
	backupsvc.Svc.Boot()
}
