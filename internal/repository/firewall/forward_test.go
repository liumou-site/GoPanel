package firewall

import (
	"path/filepath"
	"strings"
	"testing"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"

	"cnb.cool/liumou178/GoPanel/internal/config"
	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "firewall.db")})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
}

func TestPortForwardCRUD(t *testing.T) {
	newTestEnv(t)
	repo := New()

	if err := repo.Ready(); err != nil {
		t.Fatalf("Ready 失败: %v", err)
	}

	r1 := &firewalldata.PortForwardRecord{Uuid: "uuid-1", Protocol: "tcp", SrcPort: "8080", DstIP: "127.0.0.1", DstPort: "80", Enabled: true, PersistMode: firewalldata.PersistSystemd}
	r2 := &firewalldata.PortForwardRecord{Uuid: "uuid-2", Protocol: "udp", SrcPort: "5353", DstIP: "10.0.0.5", DstPort: "53", Enabled: false, PersistMode: firewalldata.PersistPanel}
	for _, m := range []*firewalldata.PortForwardRecord{r1, r2} {
		if err := repo.Create(m); err != nil {
			t.Fatalf("创建失败: %v", err)
		}
		if m.Id == 0 || m.Created == 0 || m.Updated == 0 {
			t.Fatalf("Create 未回填主键/时间戳: %+v", m)
		}
	}

	got, err := repo.GetByUuid("uuid-1")
	if err != nil || strings.Compare(got.DstPort, "80") != 0 {
		t.Fatalf("GetByUuid 异常: %v %+v", err, got)
	}
	if _, err := repo.GetByUuid("none"); err != berrors.ErrNotFound {
		t.Fatalf("不存在的 uuid 应返回 ErrNotFound, got %v", err)
	}

	// GetBySrcPort：命中与未命中（未命中返回 nil, nil）
	hit, err := repo.GetBySrcPort("tcp", "8080")
	if err != nil || hit == nil {
		t.Fatalf("GetBySrcPort 命中异常: %v %+v", err, hit)
	}
	miss, err := repo.GetBySrcPort("tcp", "9999")
	if err != nil || miss != nil {
		t.Fatalf("GetBySrcPort 未命中应为 (nil,nil): %v %+v", err, miss)
	}

	r1.Remark = "web"
	if err := repo.Update(r1); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	got, _ = repo.GetByUuid("uuid-1")
	if strings.Compare(got.Remark, "web") != 0 {
		t.Fatalf("更新未生效: %+v", got)
	}

	// UpdateRuntime：只覆盖运行态列
	if err := repo.UpdateRuntime(&firewalldata.RuntimeUpdate{
		Uuid: "uuid-2", Enabled: true, PID: 1234, LastError: "bind: address in use", UnitName: "gopanel-pf-uuid-2", PersistMode: firewalldata.PersistPanel,
	}); err != nil {
		t.Fatalf("UpdateRuntime 失败: %v", err)
	}
	got, _ = repo.GetByUuid("uuid-2")
	if !got.Enabled || got.PID != 1234 || strings.Compare(got.LastError, "bind: address in use") != 0 || strings.Compare(got.UnitName, "gopanel-pf-uuid-2") != 0 {
		t.Fatalf("UpdateRuntime 未生效: %+v", got)
	}
	if strings.Compare(got.DstIP, "10.0.0.5") != 0 || strings.Compare(got.DstPort, "53") != 0 {
		t.Fatalf("UpdateRuntime 不应覆盖配置字段: %+v", got)
	}

	rows, err := repo.List()
	if err != nil || len(rows) != 2 {
		t.Fatalf("List 异常: %d %v", len(rows), err)
	}

	if err := repo.Delete("uuid-1"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	rows, _ = repo.List()
	if len(rows) != 1 || strings.Compare(rows[0].Uuid, "uuid-2") != 0 {
		t.Fatalf("删除后应剩 uuid-2: %d", len(rows))
	}
}
