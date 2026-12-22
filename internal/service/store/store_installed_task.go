// store_installed_task.go 已安装视图补充「当前安装任务 ID」。
//
// 安装任务是后台任务中心任务（TypeApp / OperateInstall，资源键为应用 ident）；
// 已安装列表里 status=installing 的记录据此反查运行中的任务，前端点击「安装中」
// 即可重新打开进度弹窗查看实时过程输出与强制终止。
package service

import (
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"go.uber.org/zap"
)

// fillInstalledInstallTasks 为安装中的已安装记录填充当前运行中的安装任务 ID。
func fillInstalledInstallTasks(views []*storedata.InstalledView) {
	for _, view := range views {
		if view == nil || strings.Compare(view.Status, taskdata.InstallTaskRunning) != 0 {
			continue
		}
		task, err := tasksvc.Svc.RunningByResource(taskdata.TypeApp, view.Ident)
		if err != nil {
			logger.Warn(`查询安装中应用的后台任务失败`,
				zap.String(`ident`, view.Ident), zap.Error(err))
			continue
		}
		if task != nil {
			view.InstallTaskId = task.Id
		}
	}
}
