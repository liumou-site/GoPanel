package service

import (
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
)

func TestUpdateRecordOutcome(t *testing.T) {
	status, message, done := updateRecordOutcome(&taskdata.Task{Status: taskdata.StatusSuccess, Result: `更新完成`})
	if !done || status != storedata.UpdateStatusSuccess || message != `更新完成` {
		t.Fatalf("success outcome = %q %q %v", status, message, done)
	}
	status, message, done = updateRecordOutcome(&taskdata.Task{Status: taskdata.StatusFailed, ErrorMsg: `下载失败`})
	if !done || status != storedata.UpdateStatusFailed || message != `下载失败` {
		t.Fatalf("failed outcome = %q %q %v", status, message, done)
	}
	status, _, done = updateRecordOutcome(&taskdata.Task{Status: taskdata.StatusCanceled})
	if !done || status != storedata.UpdateStatusCanceled {
		t.Fatalf("canceled outcome = %q %v", status, done)
	}
	if _, _, done = updateRecordOutcome(&taskdata.Task{Status: taskdata.StatusRunning}); done {
		t.Fatalf("running task should not be terminal")
	}
}

func TestUpdateRecordTableNameAndQuery(t *testing.T) {
	if got := (storedata.UpdateRecord{}).TableName(); got != `store_update_record` {
		t.Fatalf("TableName() = %q", got)
	}
	q := &storedata.UpdateRecordQuery{Page: 0, Size: 500}
	q.Normalize()
	if q.Page != 1 || q.Size != 100 {
		t.Fatalf("Normalize() = %+v", q)
	}
}
