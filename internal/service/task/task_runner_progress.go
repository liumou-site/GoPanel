// task_runner_progress.go 任务执行器的步骤内进度上报。
//
// 任务总步骤之间由 run() 按 i*100/total 推进；长耗时步骤（检测多个应用、
// 批量删除、镜像拉取等）需要在步骤内部继续推进百分比，因此提供
// SetStepProgress / SetStepPercent 两个方法，由步骤实现按实际完成量调用。
package task

// SetStepProgress 上报当前步骤内的完成量（done/total，0 表示当前步骤刚开始）。
// 运行器会把步骤内百分比折算成任务总进度并落库；步骤总数为 0 时忽略。
func (r *Runner) SetStepProgress(done, total int) {
	if total <= 0 {
		return
	}
	if done < 0 {
		done = 0
	} else if done > total {
		done = total
	}
	r.SetStepPercent(done * 100 / total)
}

// SetStepPercent 上报当前步骤内的百分比进度（0-100）。
// 任务总进度按步骤区间 [i*100/n, (i+1)*100/n] 折算；完成前最高显示 99%，
// 终态由 finish 统一置为 100%。多次上报之间保持单调不回退；只有折算后的
// 整数百分比变化时才落库（每个步骤最多 99 次），高频调用也不会压垮数据库。
func (r *Runner) SetStepPercent(percent int) {
	if percent < 0 {
		percent = 0
	} else if percent > 100 {
		percent = 100
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.stepTotal <= 0 {
		return
	}
	overall := (r.stepIndex*100 + percent) / r.stepTotal
	if overall > 99 {
		overall = 99
	}
	if overall < r.data.Progress {
		overall = r.data.Progress
	}
	if overall == r.data.Progress {
		return
	}
	r.data.Progress = overall
	r.flushLocked()
}
