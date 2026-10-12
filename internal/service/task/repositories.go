// repositories.go 任务中心仓储单例。
package task

import taskrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/task"

// taskRepoSingleton 任务仓储（进程内单例）
var taskRepoSingleton = taskrepo.New()
