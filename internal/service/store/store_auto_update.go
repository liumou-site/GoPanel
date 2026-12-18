// store_auto_update.go 应用自动更新：按周期复用现有版本更新检查并自动升级。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings"
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	kvrepo "cnb.cool/liumou178/GoPanel/internal/repository/kv"
	storeinstalledrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeinstalled"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

const (
	kvTypeSystem             = `system`
	kvKeyStoreAutoUpdate     = `store_auto_update`
	kvKeyStoreAutoUpdateRec  = `store_auto_update_record`
	autoUpdateWaitChildLimit = 3 * time.Second
)

var (
	autoUpdateLoopOnce sync.Once
	autoUpdateRunning  atomic.Bool
)

// StoreAutoUpdateSettings 读取应用自动更新设置。
func (s *StoreService) StoreAutoUpdateSettings() settingsdata.StoreAutoUpdateSettings {
	cfg := settingsdata.StoreAutoUpdateSettings{IntervalMinutes: settingsdata.DefaultStoreAutoUpdateInterval}
	raw, ok, err := kvrepo.New().GetValue(kvTypeSystem, kvKeyStoreAutoUpdate)
	if err != nil || !ok {
		return cfg
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	settingsdata.NormalizeStoreAutoUpdateSettings(&cfg)
	return cfg
}

// SaveStoreAutoUpdateSettings 保存应用自动更新设置。
func (s *StoreService) SaveStoreAutoUpdateSettings(req settingsdata.SaveStoreAutoUpdateRequest) (settingsdata.StoreAutoUpdateSettings, error) {
	cfg := settingsdata.StoreAutoUpdateSettings{
		Enabled: req.Enabled, IntervalMinutes: req.IntervalMinutes, UpdatedAt: time.Now().Unix(),
	}
	settingsdata.NormalizeStoreAutoUpdateSettings(&cfg)
	raw, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	if err := kvrepo.New().SetValue(kvTypeSystem, kvKeyStoreAutoUpdate, string(raw), `json`); err != nil {
		return cfg, fmt.Errorf(`保存应用自动更新设置失败: %w`, err)
	}
	return cfg, nil
}

// StoreAutoUpdateRecord 读取最近一次自动更新运行记录（无记录返回零值）。
func (s *StoreService) StoreAutoUpdateRecord() settingsdata.StoreAutoUpdateRecord {
	var record settingsdata.StoreAutoUpdateRecord
	raw, ok, err := kvrepo.New().GetValue(kvTypeSystem, kvKeyStoreAutoUpdateRec)
	if err != nil || !ok {
		return record
	}
	_ = json.Unmarshal([]byte(raw), &record)
	return record
}

func saveStoreAutoUpdateRecord(record settingsdata.StoreAutoUpdateRecord) {
	raw, err := json.Marshal(record)
	if err != nil {
		return
	}
	_ = kvrepo.New().SetValue(kvTypeSystem, kvKeyStoreAutoUpdateRec, string(raw), `json`)
}

// StartStoreAutoUpdateLoop 启动后台自动更新循环（幂等，每分钟检查一次是否到期）。
func StartStoreAutoUpdateLoop() {
	autoUpdateLoopOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				cfg := StoreSvc.StoreAutoUpdateSettings()
				if !cfg.Enabled || autoUpdateRunning.Load() {
					continue
				}
				record := StoreSvc.StoreAutoUpdateRecord()
				interval := time.Duration(cfg.IntervalMinutes) * time.Minute
				if record.StartedAt != 0 && time.Since(time.Unix(record.StartedAt, 0)) < interval {
					continue
				}
				_, _ = StoreSvc.RunStoreAutoUpdateTask(`auto`)
			}
		}()
	})
}

type autoUpdateCandidate struct {
	inst   installedRow
	target string
}

type installedRow struct {
	id    uint
	ident string
	name  string
}

// RunStoreAutoUpdateTask 立即执行一次「检查更新 → 自动升级」任务，返回任务 ID。
func (s *StoreService) RunStoreAutoUpdateTask(trigger string) (string, error) {
	if !autoUpdateRunning.CompareAndSwap(false, true) {
		return ``, fmt.Errorf(`已有应用自动更新任务正在执行，请稍候`)
	}
	rows, err := storeinstalledrepo.New().ListAll()
	if err != nil {
		autoUpdateRunning.Store(false)
		return ``, err
	}
	if len(rows) == 0 {
		autoUpdateRunning.Store(false)
		return ``, fmt.Errorf(`暂无已安装应用`)
	}
	record := settingsdata.StoreAutoUpdateRecord{StartedAt: time.Now().Unix(), Trigger: trigger}
	var candidates []autoUpdateCandidate
	operator := `auto-update`
	if strings.Compare(trigger, `manual`) == 0 {
		operator = `auto-update-manual`
	}
	steps := []tasksvc.Step{
		{
			Name: `检查已安装应用更新`,
			Fn: func(ctx context.Context, runner *tasksvc.Runner) error {
				record.Checked = len(rows)
				total := len(rows)
				for i, inst := range rows {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					if strings.Compare(inst.Status, taskdata.InstallTaskRunning) == 0 {
						record.Skipped = append(record.Skipped, inst.AppName+`（任务执行中）`)
						runner.SetStepProgress(i+1, total)
						continue
					}
					if !s.checkInstalledUpdate(inst) {
						record.Skipped = append(record.Skipped, inst.AppName+`（应用已下架或缺少版本信息）`)
						runner.SetStepProgress(i+1, total)
						continue
					}
					app, err := s.storeUpgradeApp(inst)
					if err != nil {
						record.Skipped = append(record.Skipped, inst.AppName+`（不在商店中）`)
						runner.SetStepProgress(i+1, total)
						continue
					}
					spec, err := ParseStoreApp([]byte(app.Spec))
					if err != nil {
						record.Skipped = append(record.Skipped, inst.AppName+`（应用描述异常）`)
						runner.SetStepProgress(i+1, total)
						continue
					}
					info := s.storeUpgradeInfoFor(storeUpgradeInfoParams{
						App: app, Spec: spec, Installed: inst,
						CurrentVersion: inst.Version, Wait: 15 * time.Second, Force: true,
					})
					if !info.Upgradable {
						runner.SetStepProgress(i+1, total)
						continue
					}
					target := strings.TrimSpace(info.TargetTag)
					if len(target) == 0 {
						target = strings.TrimSpace(inst.Version)
					}
					candidates = append(candidates, autoUpdateCandidate{
						inst: installedRow{id: inst.Id, ident: inst.Ident, name: inst.AppName}, target: target,
					})
					runner.Logf(`发现可更新应用：%s（目标版本 %s）`, inst.AppName, target)
					runner.SetStepProgress(i+1, total)
				}
				record.Upgradable = len(candidates)
				runner.SetResult(`检查完成：%d 个应用，%d 个可更新`, record.Checked, record.Upgradable)
				return nil
			},
		},
		{
			Name: `自动升级可更新应用`,
			Fn: func(ctx context.Context, runner *tasksvc.Runner) error {
				total := len(candidates)
				for i, c := range candidates {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					updateTrigger := storedata.UpdateTriggerAuto
					if strings.Compare(trigger, `manual`) == 0 {
						updateTrigger = storedata.UpdateTriggerBatch
					}
					taskID, err := s.upgradeStore(c.inst.id, operator, c.target, updateTrigger)
					if err != nil {
						record.Failed = append(record.Failed, fmt.Sprintf(`%s: %s`, c.inst.name, err.Error()))
						runner.Logf(`✖ 触发更新失败 %s: %v`, c.inst.name, err)
						runner.SetStepProgress(i+1, total)
						continue
					}
					if err := waitStoreChildTask(ctx, taskID); err != nil {
						record.Failed = append(record.Failed, fmt.Sprintf(`%s: %s`, c.inst.name, err.Error()))
						runner.Logf(`✖ 更新失败 %s: %v`, c.inst.name, err)
						runner.SetStepProgress(i+1, total)
						continue
					}
					record.Upgraded = append(record.Upgraded, c.inst.name)
					runner.Logf(`✔ %s 已更新到 %s`, c.inst.name, c.target)
					runner.SetStepProgress(i+1, total)
				}
				runner.SetResult(`自动更新完成：成功 %d 个，失败 %d 个`, len(record.Upgraded), len(record.Failed))
				return nil
			},
		},
	}
	taskID, err := tasksvc.Svc.Start(tasksvc.StartOptions{
		Type:         taskdata.TypeApp,
		Operate:      taskdata.OperateStoreAutoUpdate,
		Name:         `应用自动更新`,
		ResourceUuid: `store-auto-update`,
		OnFinish: func(task *taskdata.Task) {
			record.FinishedAt = time.Now().Unix()
			record.TaskID = task.Id
			if len(task.Result) != 0 {
				record.Message = task.Result
			} else if len(task.ErrorMsg) != 0 {
				record.Message = task.ErrorMsg
			}
			if record.Upgraded == nil {
				record.Upgraded = []string{}
			}
			if record.Skipped == nil {
				record.Skipped = []string{}
			}
			if record.Failed == nil {
				record.Failed = []string{}
			}
			saveStoreAutoUpdateRecord(record)
			autoUpdateRunning.Store(false)
		},
	}, steps...)
	if err != nil {
		autoUpdateRunning.Store(false)
		return ``, err
	}
	record.TaskID = taskID
	return taskID, nil
}

// waitStoreChildTask 等待单个应用升级子任务结束，避免多个应用并发更新互相干扰。
func waitStoreChildTask(ctx context.Context, taskID string) error {
	timeout := time.NewTimer(30 * time.Minute)
	defer timeout.Stop()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return fmt.Errorf(`等待更新任务超时`)
		case <-ticker.C:
			task, err := tasksvc.Svc.Get(taskID)
			if err != nil {
				continue
			}
			switch task.Status {
			case taskdata.StatusSuccess:
				return nil
			case taskdata.StatusFailed:
				if len(task.ErrorMsg) != 0 {
					return fmt.Errorf(`%s`, task.ErrorMsg)
				}
				return fmt.Errorf(`更新任务执行失败`)
			case taskdata.StatusCanceled:
				return fmt.Errorf(`更新任务已取消`)
			}
		}
	}
}

// StoreAutoUpdateRunning 是否有应用自动更新任务正在执行。
func (s *StoreService) StoreAutoUpdateRunning() bool { return autoUpdateRunning.Load() }
