// restore_job.go 恢复任务编排：记录校验 → 创建后台任务 → 按类型分派执行。
package backup

import (
	"context"
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// CreateRestore 发起恢复任务（立即返回任务 ID）。
//
// 恢复中途终止会留下「一半新一半旧」的目标状态，ForceStop 必须为 false。
func (s *Service) CreateRestore(req *backupdata.RestoreRequest) (string, error) {
	rec, err := s.records.GetBy(req.RecordId)
	if err != nil {
		return ``, err
	}
	if strings.Compare(rec.Status, backupdata.StatusSuccess) != 0 {
		return ``, ErrRecordNotSuccess
	}
	if running, _ := s.records.HasRunningByTarget(rec.TargetType, rec.TargetName); running {
		return ``, ErrTargetRunning
	}
	override := req.TargetDir
	name := fmt.Sprintf(`恢复 [%s] %s（记录 #%d）`, targetTypeText(rec.TargetType), rec.TargetName, rec.Id)
	taskId, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeBackup,
		Operate:      taskdata.OperateRestore,
		Name:         name,
		ResourceUuid: `restore-` + rec.TargetType + `-` + rec.TargetName,
		ForceStop:    false, // 恢复不可强杀
	}, tasksvc.Step{Name: `执行恢复`, Fn: s.restoreStep(rec, override)})
	if err != nil {
		return ``, err
	}
	return taskId, nil
}

// restoreStep 恢复任务步骤闭包。
func (s *Service) restoreStep(rec *backupdata.BackupRecord, override string) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`开始恢复 [%s] %s（备份记录 #%d）`, targetTypeText(rec.TargetType), rec.TargetName, rec.Id)
		var err error
		switch rec.TargetType {
		case backupdata.TargetApp:
			err = s.restoreAppPackage(rec)
		case backupdata.TargetDatabase:
			err = s.restoreDatabasePackage(rec)
		case backupdata.TargetDirectory:
			err = s.restoreDirectoryPackage(rec, override)
		default:
			err = berrors.ErrInvalidInput
		}
		if err != nil {
			return err
		}
		r.SetResult(`恢复完成`)
		return nil
	}
}
