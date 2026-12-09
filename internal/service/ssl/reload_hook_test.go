package ssl

import (
	"context"
	"errors"
	"strings"
	"testing"

	certificatedata "cnb.cool/liumou178/GoPanel/internal/model/certificate"
	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"
	taskdata "cnb.cool/liumou178/GoPanel/internal/model/task"

	"cnb.cool/liumou178/GoPanel/internal/store"
)

// TestReloadHookInvokedOnRenew 续期成功后应触发绑定站点重载钩子：
// 同步续期（RenewACME）、任务化续期（RenewACMETask）与私有 CA 续期（Renew）
// 都会触发；续期失败不得触发（避免重载到未更新的旧证书状态）。
func TestReloadHookInvokedOnRenew(t *testing.T) {
	stub := &stubACMEIssuer{}
	newSSLTestEnv(t, stub)
	svc := NewService()

	// RenewACME 返回视图会统计证书被站点引用次数（reverse_proxy 表），
	// 基础测试环境未迁移该表，此处补迁移
	if db, err := store.GetDB(); err == nil {
		if err := db.AutoMigrate(&proxydata.ReverseProxy{}); err != nil {
			t.Fatalf(`迁移 reverse_proxy 表失败: %v`, err)
		}
	}

	oldHook := ReloadSitesForCert
	defer func() { ReloadSitesForCert = oldHook }()

	var called []string
	ReloadSitesForCert = func(certUuid string, certName string) (int, []string) {
		called = append(called, certUuid)
		return 0, nil
	}

	row := &certificatedata.Certificate{
		Name: `reload-hook-cert`, Domains: `e.example.com`,
		Source: certificatedata.CertSourceACME, CA: `letsencrypt`,
		DNSAccountUuid: `0192d3e4-0000-7000-8000-000000000001`, KeyType: `2048`,
	}
	row.ApplyDefaults()
	if err := certificateRepo.Create(row); err != nil {
		t.Fatalf(`准备证书数据失败: %v`, err)
	}

	// 同步续期路径（自动续签调度器复用）
	if _, err := svc.RenewACME(context.Background(), row.Uuid, nil); err != nil {
		t.Fatalf(`同步续期失败: %v`, err)
	}
	if len(called) != 1 || strings.Compare(called[0], row.Uuid) != 0 {
		t.Fatalf(`同步续期后应调用一次重载钩子（证书 %s），得到 %v`, row.Uuid, called)
	}

	// 任务化续期路径（HTTP 续期按钮走这里）
	taskID, err := svc.RenewACMETask(row.Uuid, nil)
	if err != nil {
		t.Fatalf(`创建续期任务失败: %v`, err)
	}
	if m := waitTask(t, taskID); strings.Compare(m.Status, taskdata.StatusSuccess) != 0 {
		t.Fatalf(`续期任务应成功: %s / %s`, m.Status, m.ErrorMsg)
	}
	if len(called) != 2 || strings.Compare(called[1], row.Uuid) != 0 {
		t.Fatalf(`任务化续期后应再调用一次重载钩子，得到 %v`, called)
	}

	// 私有 CA 续期路径（同一张云平台证书改由内部源续期会报错，另建内部证书验证）
	internalView, err := svc.Issue(&Input{
		Name: `internal-renew-cert`, Domains: []string{`f.example.com`}, KeyType: `2048`,
	})
	if err != nil {
		t.Fatalf(`签发私有证书失败: %v`, err)
	}
	if _, err := svc.Renew(internalView.Uuid, nil); err != nil {
		t.Fatalf(`私有证书续期失败: %v`, err)
	}
	if len(called) != 3 || strings.Compare(called[2], internalView.Uuid) != 0 {
		t.Fatalf(`私有证书续期后应再调用一次重载钩子，得到 %v`, called)
	}

	// 续期失败：不得触发钩子
	before := len(called)
	acmeIssuer = func(string) (acmeIssuerClient, error) {
		return &stubACMEIssuer{err: errors.New(`CA 拒绝续期`)}, nil
	}
	if _, err := svc.RenewACME(context.Background(), row.Uuid, nil); err == nil {
		t.Fatalf(`桩失败下续期应报错`)
	}
	if len(called) != before {
		t.Fatalf(`续期失败不应触发重载钩子: %v`, called)
	}
}
