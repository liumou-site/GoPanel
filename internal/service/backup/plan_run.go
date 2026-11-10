// plan_run.go 计划执行体：目标展开、单目标同步备份、重试与保留份数清理。
package backup

import (
	"fmt"
	"path/filepath"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	dbrepo "cnb.cool/liumou178/GoPanel/internal/repository/database"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"

	"go.uber.org/zap"
)

// planTarget 计划展开后的单个目标。
type planTarget struct {
	Id     uint   // 目标 ID（目录为 0）
	Name   string // 目标名（应用标识 / 实例名 / 目录绝对路径）
	Detail string // 附加信息（库名 / 排除规则）
}

// expandPlanTargets 展开计划目标（TargetIds 空 = 全部）。
func (s *Service) expandPlanTargets(plan *backupdata.BackupPlan) ([]planTarget, error) {
	ids := plan.TargetIdList()
	switch plan.TargetType {
	case backupdata.TargetApp:
		rows, _, err := storeinstalledrepo.New().List(&storedata.InstalledQueryRequest{Size: 500})
		if err != nil {
			return nil, err
		}
		targets := make([]planTarget, 0, len(rows))
		for _, m := range rows {
			if len(ids) > 0 && !containsUint(ids, m.Id) {
				continue
			}
			targets = append(targets, planTarget{Id: m.Id, Name: m.Ident})
		}
		return targets, nil
	case backupdata.TargetDatabase:
		rows, err := dbrepo.New().ListAll(``)
		if err != nil {
			return nil, err
		}
		targets := make([]planTarget, 0, len(rows))
		for _, m := range rows {
			if len(ids) > 0 && !containsUint(ids, m.Id) {
				continue
			}
			targets = append(targets, planTarget{Id: m.Id, Name: m.Name, Detail: `*`})
		}
		return targets, nil
	case backupdata.TargetDirectory:
		roots := dirBackupRoots()
		targets := make([]planTarget, 0, len(roots))
		for i, root := range roots {
			if len(ids) > 0 && !containsUint(ids, uint(i+1)) {
				continue
			}
			targets = append(targets, planTarget{Id: 0, Name: root})
		}
		return targets, nil
	}
	return nil, errInvalidPlanTarget
}

// containsUint 判断集合是否包含。
func containsUint(set []uint, v uint) bool {
	for _, item := range set {
		if item == v {
			return true
		}
	}
	return false
}

// errInvalidPlanTarget 目录计划目标展开的类型兜底错误。
var errInvalidPlanTarget = fmt.Errorf(`不支持的计划目标类型`)

// RunPlanOnce 立即执行一次计划（异步）。
func (s *Service) RunPlanOnce(planId uint) {
	go s.jobRun(planId)
}

// jobRun 计划执行入口（cron 触发 / 手动立即执行共用）。
func (s *Service) jobRun(planId uint) {
	plan, err := s.plans.GetBy(planId)
	if err != nil || !plan.Enabled {
		return
	}
	if plan.Running {
		logger.Warn(`备份计划重叠执行已跳过`, zap.Uint(`plan_id`, planId))
		return
	}
	if err = s.plans.SetRunning(planId, true); err != nil {
		return
	}
	defer func() { _ = s.plans.SetRunning(planId, false) }()
	started := util.ToUint(time.Now().Unix())
	targets, err := s.expandPlanTargets(plan)
	if err != nil {
		_ = s.plans.UpdateRunState(backupdata.UpdateRunStateParams{
			ID: planId, LastRunAt: started, Status: backupdata.StatusFailed,
			Message: err.Error(), NextRunAt: nextOrZero(plan.Spec),
		})
		return
	}
	failed := 0
	for _, t := range targets {
		if running, _ := s.records.HasRunningByTarget(plan.TargetType, t.Name); running {
			continue
		}
		if runErr := s.runPlanTarget(plan, t); runErr != nil {
			failed++
		}
	}
	status, msg := backupdata.StatusSuccess, fmt.Sprintf(`已备份 %d 个目标`, len(targets)-failed)
	if failed > 0 {
		status = backupdata.StatusFailed
		msg = fmt.Sprintf(`%d 个目标失败（共 %d 个）`, failed, len(targets))
	}
	_ = s.plans.UpdateRunState(backupdata.UpdateRunStateParams{
		ID: planId, LastRunAt: started, Status: status,
		Message: msg, NextRunAt: nextOrZero(plan.Spec),
	})
}

// nextOrZero 计算下次执行时间（解析失败回退 0）。
func nextOrZero(spec string) uint {
	if next, err := nextRunAt(spec); err == nil {
		return next
	}
	return 0
}

// runPlanTarget 执行计划中的单个目标：落记录 → 重试执行 → 保留清理。
func (s *Service) runPlanTarget(plan *backupdata.BackupPlan, t planTarget) error {
	rec := &backupdata.BackupRecord{
		PlanId:     plan.Id,
		Trigger:    backupdata.TriggerPlan,
		TargetType: plan.TargetType,
		TargetId:   t.Id,
		TargetName: t.Name,
		DetailName: t.Detail,
		Status:     backupdata.StatusWaiting,
	}
	accounts, err := s.backupAccountsFor(plan.AccountIdList())
	if err != nil {
		return err
	}
	if err = s.records.Create(rec); err != nil {
		return err
	}
	rec.Status = backupdata.StatusRunning
	_ = s.records.Update(rec)
	attempts := plan.Retry + 1
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		lastErr = s.executeBackup(rec, accounts)
		if lastErr == nil {
			break
		}
		logger.Warn(`计划备份失败，准备重试`,
			zap.Uint(`plan_id`, plan.Id),
			zap.String(`target`, t.Name),
			zap.Int(`attempt`, attempt),
			zap.Error(lastErr),
		)
	}
	if lastErr != nil {
		return lastErr
	}
	s.applyRetention(plan, rec.TargetType, rec.TargetName)
	return nil
}

// executeBackup 备份执行体（手工任务步骤与计划执行共用）：打包 → 上传 → 回写记录。
func (s *Service) executeBackup(rec *backupdata.BackupRecord, accounts []*backupdata.BackupAccount) error {
	pkgPath, size, err := s.buildPackageByType(rec)
	if err != nil {
		s.failRecord(rec, err)
		return err
	}
	rec.Size = size
	_ = s.records.Update(rec)
	key := objectKey(rec.TargetType, rec.TargetName, filepath.Base(pkgPath))
	if err = s.uploadToAccounts(accounts, pkgPath, key); err != nil {
		s.failRecord(rec, err)
		return err
	}
	rec.Status = backupdata.StatusSuccess
	rec.Message = ``
	_ = s.records.Update(rec)
	return nil
}

// applyRetention 保留策略：同一「计划 + 目标」超出 Retention 的记录逐账号删对象后删行。
func (s *Service) applyRetention(plan *backupdata.BackupPlan, targetType, targetName string) {
	if plan.Retention < 1 {
		return
	}
	records, err := s.records.ListByTarget(plan.Id, targetType, targetName)
	if err != nil {
		return
	}
	if len(records) <= plan.Retention {
		return
	}
	for _, old := range records[plan.Retention:] {
		key := objectKey(old.TargetType, old.TargetName, old.FileName)
		_ = s.deleteObjectEverywhere(old, key)
		_ = s.records.Delete(old.Id)
	}
}
