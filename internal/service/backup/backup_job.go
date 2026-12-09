// backup_job.go 备份 / 恢复任务编排：入参校验 → 落记录 → 创建后台任务。
package backup

import (
	"context"
	"fmt"
	"strings"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	dbmodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// ListDirectoryTargets 目录备份可选根（目标下拉数据源）。
func (s *Service) ListDirectoryTargets() ([]*backupdata.TargetView, error) {
	views := make([]*backupdata.TargetView, 0, len(dirBackupRoots()))
	for _, root := range dirBackupRoots() {
		views = append(views, &backupdata.TargetView{Id: 0, Name: root, Detail: `白名单根目录`})
	}
	return views, nil
}

// CreateBackup 手工发起备份任务（立即返回任务 ID）。
func (s *Service) CreateBackup(req *backupdata.BackupCreate) (string, error) {
	rec, err := s.prepareBackupRecord(req)
	if err != nil {
		return ``, err
	}
	if running, _ := s.records.HasRunningByTarget(rec.TargetType, rec.TargetName); running {
		return ``, ErrTargetRunning
	}
	accounts, err := s.backupAccountsFor(req.AccountIds)
	if err != nil {
		return ``, err
	}
	if err = s.records.Create(rec); err != nil {
		return ``, err
	}
	name := fmt.Sprintf(`备份 [%s] %s`, targetTypeText(rec.TargetType), rec.TargetName)
	taskId, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeBackup,
		Operate:      taskdata.OperateBackup,
		Name:         name,
		ResourceUuid: `backup-` + rec.TargetType + `-` + rec.TargetName,
		ForceStop:    true, // 备份无害：终止只留半个包，下次重跑
	}, tasksvc.Step{Name: `执行备份`, Fn: s.backupStep(rec, accounts)})
	if err != nil {
		_ = s.records.Delete(rec.Id)
		return ``, err
	}
	rec.TaskId = taskId
	rec.Status = backupdata.StatusRunning
	if err = s.records.Update(rec); err != nil {
		return taskId, err
	}
	return taskId, nil
}

// prepareBackupRecord 校验请求并组装待执行记录。
func (s *Service) prepareBackupRecord(req *backupdata.BackupCreate) (*backupdata.BackupRecord, error) {
	if !backupdata.ValidTarget(req.TargetType) {
		return nil, berrors.ErrInvalidInput
	}
	rec := &backupdata.BackupRecord{
		Trigger:    backupdata.TriggerManual,
		TargetType: req.TargetType,
		Status:     backupdata.StatusWaiting,
		Message:    strings.TrimSpace(req.Remark),
	}
	switch req.TargetType {
	case backupdata.TargetApp:
		app, err := s.resolveApp(req.TargetId)
		if err != nil {
			return nil, err
		}
		rec.TargetId = app.Id
		rec.TargetName = app.Ident
	case backupdata.TargetDatabase:
		instance, err := dbrepo.New().GetBy(&dbmodel.QueryRequest{Id: req.TargetId})
		if err != nil {
			return nil, err
		}
		rec.TargetId = instance.Id
		rec.TargetName = instance.Name
		rec.DetailName = req.DbName
		if strings.Compare(rec.DetailName, ``) == 0 {
			rec.DetailName = `*`
		}
	case backupdata.TargetDirectory:
		target, err := validateDirTarget(req.TargetPath)
		if err != nil {
			return nil, err
		}
		rec.TargetName = target
		rec.DetailName = strings.Join(req.Excludes, `,`)
	}
	return rec, nil
}

// backupAccountsFor 解析上传账号集合（空 = 内置本地账号）。
func (s *Service) backupAccountsFor(ids []uint) ([]*backupdata.BackupAccount, error) {
	if len(ids) == 0 {
		local, err := s.accounts.GetByName(builtinLocalName)
		if err != nil {
			return nil, err
		}
		return []*backupdata.BackupAccount{local}, nil
	}
	return s.accounts.ListEnabled(ids)
}

// backupStep 备份任务步骤闭包（执行体与计划运行共用 executeBackup）。
func (s *Service) backupStep(rec *backupdata.BackupRecord, accounts []*backupdata.BackupAccount) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		r.Logf(`开始备份 [%s] %s`, targetTypeText(rec.TargetType), rec.TargetName)
		if err := s.executeBackup(rec, accounts); err != nil {
			return err
		}
		r.SetResult(`备份完成（%s）`, humanSize(rec.Size))
		return nil
	}
}

// buildPackageByType 按目标类型分派打包执行体。
func (s *Service) buildPackageByType(rec *backupdata.BackupRecord) (string, int64, error) {
	switch rec.TargetType {
	case backupdata.TargetApp:
		return s.buildAppPackage(rec)
	case backupdata.TargetDatabase:
		return s.buildDatabasePackage(rec)
	case backupdata.TargetDirectory:
		return s.buildDirectoryPackage(rec)
	default:
		return ``, 0, berrors.ErrInvalidInput
	}
}

// uploadToAccounts 逐账号上传（本地内置账号跳过：包已在本地备份根内）。
func (s *Service) uploadToAccounts(accounts []*backupdata.BackupAccount, pkgPath, key string) error {
	for _, acc := range accounts {
		if acc.IsLocal() {
			continue
		}
		st, err := NewStorage(acc)
		if err != nil {
			return fmt.Errorf(`账号 %s 存储初始化失败: %w`, acc.Name, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), uploadTimeout)
		err = st.Put(ctx, pkgPath, key)
		cancel()
		if err != nil {
			return fmt.Errorf(`上传到账号 %s 失败: %w`, acc.Name, err)
		}
	}
	return nil
}

// targetTypeText 目标类型展示名。
func targetTypeText(t string) string {
	switch t {
	case backupdata.TargetApp:
		return `应用`
	case backupdata.TargetDatabase:
		return `数据库`
	case backupdata.TargetDirectory:
		return `目录`
	}
	return t
}
