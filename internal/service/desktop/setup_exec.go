// setup_exec.go 一键配置的安装命令执行（实时写入任务日志）。
//
// apt-get 安装桌面环境动辄十几分钟，等跑完再一次性回显会让前端长时间无反馈；
// 这里直接委托 task.Runner.RunStreamed，把合并输出逐行 Logf，让 TaskProgress 每秒都能刷进度。
// 流式能力在 task 包统一实现，servicemgr 的安装逻辑也复用同一份，见 task/task_streamed.go。
package desktop

import (
	"context"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// runSystemctl 执行 systemctl 子命令（enable/start/set-default 等）。
func runSystemctl(ctx context.Context, r *tasksvc.Runner, args ...string) error {
	return r.RunStreamed(ctx, append([]string{`systemctl`}, args...), nil)
}

// runDocker 执行 docker 子命令（guacd 兜底用）。
func runDocker(ctx context.Context, r *tasksvc.Runner, args ...string) error {
	return r.RunStreamed(ctx, append([]string{`docker`}, args...), nil)
}
