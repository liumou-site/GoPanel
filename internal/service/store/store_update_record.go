// store_update_record.go 应用更新记录：统一写入所有更新触发来源并跟踪任务终态。
package service

import (
	"log"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	storeupdaterecordrepo "cnb.cool/liumou178/GoPanel/internal/repository/storeupdaterecord"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

const updateRecordPollInterval = 2 * time.Second

// ListStoreUpdateRecords 分页查询应用更新记录。
func (s *StoreService) ListStoreUpdateRecords(query *storedata.UpdateRecordQuery) ([]*storedata.UpdateRecord, int64, error) {
	if query == nil {
		query = &storedata.UpdateRecordQuery{}
	}
	return storeupdaterecordrepo.New().List(query)
}

func recordStoreUpdateFailure(p *storedata.StoreUpdateFailureParams) {
	if p == nil || p.Installed == nil {
		return
	}
	installed := p.Installed
	now := time.Now().Unix()
	row := &storedata.UpdateRecord{
		Ident: installed.Ident, AppName: installed.AppName, AppType: p.Type,
		FromVersion: strings.TrimSpace(p.FromVersion), ToVersion: strings.TrimSpace(p.ToVersion),
		Trigger: p.Trigger, Operator: p.Operator, Status: storedata.UpdateStatusFailed,
		Message: strings.TrimSpace(p.Message), StartedAt: now, FinishedAt: now,
	}
	if err := storeupdaterecordrepo.New().Create(row); err != nil {
		log.Printf(`写入应用更新失败记录失败 ident=%s: %v`, installed.Ident, err)
	}
}

func recordStoreUpdateStart(p *storedata.StoreUpdateStartParams) {
	if p == nil || p.Installed == nil {
		return
	}
	installed := p.Installed
	row := &storedata.UpdateRecord{
		Ident: installed.Ident, AppName: installed.AppName, AppType: p.Type,
		FromVersion: strings.TrimSpace(p.FromVersion), ToVersion: strings.TrimSpace(p.ToVersion),
		Trigger: p.Trigger, Operator: p.Operator, TaskID: p.TaskID,
		Status: storedata.UpdateStatusRunning, StartedAt: time.Now().Unix(),
	}
	if err := storeupdaterecordrepo.New().Create(row); err != nil {
		log.Printf(`写入应用更新记录失败 ident=%s: %v`, installed.Ident, err)
		return
	}
	go watchStoreUpdateRecord(row.Id, p.TaskID)
}

func watchStoreUpdateRecord(recordID uint, taskID string) {
	deadline := time.Now().Add(30 * time.Minute)
	ticker := time.NewTicker(updateRecordPollInterval)
	defer ticker.Stop()
	for time.Now().Before(deadline) {
		task, err := tasksvc.Svc.Get(taskID)
		if err == nil && task != nil {
			status, message, done := updateRecordOutcome(task)
			if done {
				_ = storeupdaterecordrepo.New().Finish(recordID, status, message, time.Now().Unix())
				return
			}
		}
		<-ticker.C
	}
	_ = storeupdaterecordrepo.New().Finish(recordID, storedata.UpdateStatusFailed, `等待更新任务结束超时`, time.Now().Unix())
}

func updateRecordOutcome(task *taskdata.Task) (status, message string, done bool) {
	switch task.Status {
	case taskdata.StatusSuccess:
		return storedata.UpdateStatusSuccess, strings.TrimSpace(task.Result), true
	case taskdata.StatusFailed:
		msg := strings.TrimSpace(task.ErrorMsg)
		if len(msg) == 0 {
			msg = `更新任务执行失败`
		}
		return storedata.UpdateStatusFailed, msg, true
	case taskdata.StatusCanceled:
		return storedata.UpdateStatusCanceled, `更新任务已取消`, true
	default:
		return ``, ``, false
	}
}
