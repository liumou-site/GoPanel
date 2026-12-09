package bastionsession

import (
	"path/filepath"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

func newTestEnv(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "bastionsession.db")})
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

// seed 写入一条在线会话
func seed(t *testing.T, id string, hostUuid string, startAt uint) *bastiondata.Session {
	t.Helper()
	m := &bastiondata.Session{
		SessionId: id,
		HostUuid:  hostUuid,
		HostName:  "web-" + id,
		HostAddr:  "10.0.0.1:22",
		Account:   "root",
		Username:  "admin",
		Protocol:  bastiondata.ProtocolSSH,
		Status:    bastiondata.SessionStatusOnline,
		StartAt:   startAt,
	}
	if err := New().Create(m); err != nil {
		t.Fatalf("登记会话失败: %v", err)
	}
	if m.Id == 0 {
		t.Fatal("创建后应回填主键")
	}
	return m
}

func TestSessionCreateAndFinish(t *testing.T) {
	newTestEnv(t)
	repo := New()
	seed(t, "sess-1", "0192d3e4-0000-7000-8000-000000000007", 1000)

	online, err := repo.CountOnline()
	if err != nil || online != 1 {
		t.Fatalf("在线会话数应为 1: %d err=%v", online, err)
	}
	// 结束会话
	fin := &bastiondata.Session{
		SessionId:  "sess-1",
		Status:     bastiondata.SessionStatusClosed,
		CloseBy:    bastiondata.CloseBySelf,
		EndAt:      1300,
		ReplayPath: "2026-09-22/sess-1.cast",
		ReplaySize: 2048,
	}
	if err := repo.Finish(fin); err != nil {
		t.Fatalf("结束会话失败: %v", err)
	}
	got, err := repo.GetBySessionID("sess-1")
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if strings.Compare(got.Status, bastiondata.SessionStatusClosed) != 0 || got.EndAt != 1300 {
		t.Fatalf("结束信息未回写: %+v", got)
	}
	if strings.Compare(got.ReplayPath, "2026-09-22/sess-1.cast") != 0 || got.ReplaySize != 2048 {
		t.Fatalf("录制信息未回写: %+v", got)
	}
	if got.Duration() != 300 {
		t.Fatalf("会话时长应为 300 秒: %d", got.Duration())
	}
	if n, _ := repo.CountOnline(); n != 0 {
		t.Fatalf("结束后在线数应为 0: %d", n)
	}
	// 会话不存在
	if err := repo.Finish(&bastiondata.Session{SessionId: "missing"}); err == nil {
		t.Fatal("结束不存在的会话应返回错误")
	}
	if _, err := repo.GetBySessionID("missing"); err == nil {
		t.Fatal("读取不存在的会话应返回错误")
	}
}

func TestSessionListFilter(t *testing.T) {
	newTestEnv(t)
	repo := New()
	seed(t, "a1", "0192d3e4-0000-7000-8000-000000000001", 1000)
	seed(t, "b2", "0192d3e4-0000-7000-8000-000000000002", 2000)
	seed(t, "c3", "0192d3e4-0000-7000-8000-000000000001", 3000)

	rows, total, err := repo.List(&bastiondata.SessionQuery{HostUuid: "0192d3e4-0000-7000-8000-000000000001", Page: 1, Size: 10})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("按主机过滤异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if rows[0].StartAt != 3000 {
		t.Fatalf("应按开始时间倒序: %+v", rows)
	}
	rows, total, err = repo.List(&bastiondata.SessionQuery{Keyword: "b2", Page: 1, Size: 10})
	if err != nil || total != 1 || strings.Compare(rows[0].SessionId, "b2") != 0 {
		t.Fatalf("关键字过滤异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	rows, total, err = repo.List(&bastiondata.SessionQuery{From: 2000, To: 2500, Page: 1, Size: 10})
	if err != nil || total != 1 || strings.Compare(rows[0].SessionId, "b2") != 0 {
		t.Fatalf("时间区间过滤异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if _, total, _ = repo.List(nil); total != 3 {
		t.Fatalf("无条件查询应返回全部: %d", total)
	}
}

func TestSessionCloseAllOnline(t *testing.T) {
	newTestEnv(t)
	repo := New()
	seed(t, "x1", "0192d3e4-0000-7000-8000-000000000001", 1000)
	seed(t, "x2", "0192d3e4-0000-7000-8000-000000000002", 1100)

	affected, err := repo.CloseAllOnline(bastiondata.CloseByError, "服务重启")
	if err != nil || affected != 2 {
		t.Fatalf("批量结束应影响 2 条: %d err=%v", affected, err)
	}
	got, err := repo.GetBySessionID("x1")
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if strings.Compare(got.CloseBy, bastiondata.CloseByError) != 0 || got.EndAt == 0 {
		t.Fatalf("批量结束信息不正确: %+v", got)
	}
	if n, _ := repo.CountOnline(); n != 0 {
		t.Fatalf("批量结束后在线数应为 0: %d", n)
	}
}
