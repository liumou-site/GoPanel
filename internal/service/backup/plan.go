// plan.go 备份计划 CRUD：cron 校验、下次执行时间计算、启停。
package backup

import (
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/util"

	"github.com/robfig/cron/v3"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	backupdata "cnb.cool/liumou178/GoPanel/internal/model/backup"
)

// cronParser 计划表达式解析器（5 段标准 cron，忽略秒/年段差异）。
var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// nextRunAt 计算 cron 表达式的下次执行时间（Unix 秒）。
func nextRunAt(spec string) (uint, error) {
	schedule, err := cronParser.Parse(strings.TrimSpace(spec))
	if err != nil {
		return 0, ErrSpecInvalid
	}
	return util.ToUint(schedule.Next(time.Now()).Unix()), nil
}

// ListPlans 计划列表（含派生字段）。
func (s *Service) ListPlans() ([]*backupdata.PlanView, error) {
	rows, err := s.plans.List()
	if err != nil {
		return nil, err
	}
	views := make([]*backupdata.PlanView, 0, len(rows))
	for _, m := range rows {
		views = append(views, planView(m))
	}
	return views, nil
}

// planView 实体 → 视图。
func planView(m *backupdata.BackupPlan) *backupdata.PlanView {
	view := &backupdata.PlanView{BackupPlan: *m}
	view.TargetCount = len(m.TargetIdList())
	view.AccountCnt = len(m.AccountIdList())
	return view
}

// CreatePlan 新建计划。
func (s *Service) CreatePlan(req *backupdata.PlanCreate) (*backupdata.PlanView, error) {
	if strings.Compare(strings.TrimSpace(req.Name), ``) == 0 || len(req.Name) > 120 {
		return nil, berrors.ErrInvalidInput
	}
	if !backupdata.ValidTarget(req.TargetType) {
		return nil, berrors.ErrInvalidInput
	}
	next, err := nextRunAt(req.Spec)
	if err != nil {
		return nil, err
	}
	m := &backupdata.BackupPlan{
		Name:       strings.TrimSpace(req.Name),
		TargetType: req.TargetType,
		TargetIds:  normalizeIdCsv(req.TargetIds),
		Spec:       strings.TrimSpace(req.Spec),
		AccountIds: normalizeIdCsv(req.AccountIds),
		Retention:  req.Retention,
		Retry:      req.Retry,
		Enabled:    req.Enabled,
		NextRunAt:  next,
		Remark:     strings.TrimSpace(req.Remark),
	}
	if m.Retention < 1 {
		m.Retention = 1
	}
	if m.Retry < 0 {
		m.Retry = 0
	}
	if err = s.plans.Create(m); err != nil {
		return nil, err
	}
	GlobalScheduler.Reload()
	return planView(m), nil
}

// UpdatePlan 修改计划（cron 变更时重算下次执行时间）。
func (s *Service) UpdatePlan(req *backupdata.PlanUpdate) error {
	m, err := s.plans.GetBy(req.Id)
	if err != nil {
		return err
	}
	if req.Name != nil {
		if name := strings.TrimSpace(*req.Name); strings.Compare(name, ``) != 0 && len(name) <= 120 {
			m.Name = name
		}
	}
	if req.TargetIds != nil {
		m.TargetIds = normalizeIdCsv(*req.TargetIds)
	}
	if req.AccountIds != nil {
		m.AccountIds = normalizeIdCsv(*req.AccountIds)
	}
	if req.Retention != nil && *req.Retention >= 1 {
		m.Retention = *req.Retention
	}
	if req.Retry != nil && *req.Retry >= 0 {
		m.Retry = *req.Retry
	}
	if req.Remark != nil {
		m.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.Spec != nil {
		next, specErr := nextRunAt(*req.Spec)
		if specErr != nil {
			return specErr
		}
		m.Spec = strings.TrimSpace(*req.Spec)
		m.NextRunAt = next
	}
	if err = s.plans.Update(m); err != nil {
		return err
	}
	GlobalScheduler.Reload()
	return nil
}

// DeletePlan 删除计划。
func (s *Service) DeletePlan(id uint) error {
	if err := s.plans.Delete(id); err != nil {
		return err
	}
	GlobalScheduler.Reload()
	return nil
}

// SetPlanEnabled 启用 / 停用计划（启用时重算下次执行时间）。
func (s *Service) SetPlanEnabled(id uint, enabled bool) error {
	m, err := s.plans.GetBy(id)
	if err != nil {
		return err
	}
	m.Enabled = enabled
	if enabled {
		if next, nextErr := nextRunAt(m.Spec); nextErr == nil {
			m.NextRunAt = next
		}
	}
	if err = s.plans.Update(m); err != nil {
		return err
	}
	GlobalScheduler.Reload()
	return nil
}

// normalizeIdCsv 清洗逗号分隔 ID 串（去空白项）。
func normalizeIdCsv(raw string) string {
	fields := strings.Split(strings.TrimSpace(raw), `,`)
	kept := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); strings.Compare(f, ``) != 0 {
			kept = append(kept, f)
		}
	}
	return strings.Join(kept, `,`)
}
