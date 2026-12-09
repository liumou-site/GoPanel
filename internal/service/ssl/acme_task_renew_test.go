package ssl

import (
	"errors"
	"strings"
	"testing"
	"time"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// acme_task_renew_test.go 续期任务的并发防重入口径。
// TestRenewACMETaskRejectsRunning 同一证书续期任务防重入（1Panel 同类做法）
func TestRenewACMETaskRejectsRunning(t *testing.T) {
	block := make(chan struct{})
	stub := &stubACMEIssuer{block: block}
	newSSLTestEnv(t, stub)
	svc := NewService()

	// 先落一张云平台证书作为续期对象
	row := &certificatedata.Certificate{
		Name: `renew-cert`, Domains: `d.example.com`,
		Source: certificatedata.CertSourceACME, CA: `letsencrypt`,
		DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`, KeyType: `2048`,
	}
	row.ApplyDefaults()
	if err := certificateRepo.Create(row); err != nil {
		t.Fatalf(`准备证书数据失败: %v`, err)
	}

	first, err := svc.RenewACMETask(row.Uuid, nil)
	if err != nil {
		t.Fatalf(`首个续期任务应创建成功: %v`, err)
	}
	// 等首个任务真正进入执行（阻塞在桩客户端里）
	deadline := time.Now().Add(2 * time.Second)
	for stub.calls == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := svc.RenewACMETask(row.Uuid, nil); !errors.Is(err, tasksvc.ErrTaskRunning) {
		t.Fatalf(`同证书并发续期应被拒绝: %v`, err)
	}
	close(block)
	if m := waitTask(t, first); strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		t.Fatalf(`首个任务应成功: %s / %s`, m.Status, m.ErrorMsg)
	}
}
