package bastion

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"

	"cnb.cool/liumou178/GoPanel/internal/config"
	"cnb.cool/liumou178/GoPanel/internal/store"
)

// newBastionTestDB 准备会话用例所需的 sqlite 环境（含迁移），并重置在线注册表。
func newBastionTestDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: "sqlite", Database: filepath.Join(t.TempDir(), "bastion.db")})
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
	onlineSessions.Reset()
	t.Cleanup(func() { onlineSessions.Reset() })
	// 最后登记、最先执行：先等审计落库协程收尾，再关库 / 删临时目录，
	// 避免在途写事务的日志文件在 RemoveAll 期间闪现（TempDir 清理竞态）。
	t.Cleanup(auditInFlight.Wait)
}

// openTestSession 建立一个测试会话。
func openTestSession(t *testing.T, svc *SessionService) *LiveSession {
	t.Helper()
	live, err := svc.Open(&SessionOpenInput{
		HostUuid: "0192d3e4-0000-7000-8000-000000000003",
		HostName: "web-1",
		HostAddr: "10.0.0.1:22",
		Account:  "root",
		Username: "admin",
		ClientIP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("建立会话失败: %v", err)
	}
	return live
}

func TestSessionOpenRegistersAndPersists(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)

	if len(live.SessionID) != 32 {
		t.Fatalf("会话号应为 32 位 hex: %q", live.SessionID)
	}
	if OnlineSessionCount() != 1 {
		t.Fatalf("注册表应有 1 个在线会话: %d", OnlineSessionCount())
	}
	views := svc.Online()
	if len(views) != 1 || !views[0].Online || strings.Compare(views[0].Status, bastiondata.SessionStatusOnline) != 0 {
		t.Fatalf("在线视图异常: %+v", views)
	}
	if strings.Compare(views[0].HostName, "web-1") != 0 || strings.Compare(views[0].Account, "root") != 0 || views[0].Monitors != 0 {
		t.Fatalf("在线视图字段异常: %+v", views[0])
	}
	rows, total, err := svc.List(&bastiondata.SessionQuery{})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("落库查询异常: rows=%d total=%d err=%v", len(rows), total, err)
	}
	if strings.Compare(rows[0].Protocol, bastiondata.ProtocolSSH) != 0 || strings.Compare(rows[0].ClientIP, "127.0.0.1") != 0 {
		t.Fatalf("落库字段异常: %+v", rows[0])
	}
	// 详情优先取内存
	detail, err := svc.Get(live.SessionID)
	if err != nil || !detail.Online {
		t.Fatalf("在线会话详情应取内存: %+v err=%v", detail, err)
	}
}

func TestSessionOpenRejectsInvalidInput(t *testing.T) {
	onlineSessions.Reset()
	svc := NewSessionService()
	if _, err := svc.Open(nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空入参应返回 ErrInvalidInput: %v", err)
	}
	if _, err := svc.Open(&SessionOpenInput{HostUuid: ""}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("缺少主机应返回 ErrInvalidInput: %v", err)
	}
}

func TestSessionFinishWritesBack(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)

	if err := svc.Finish(live.SessionID, bastiondata.CloseBySelf, ""); err != nil {
		t.Fatalf("结束会话失败: %v", err)
	}
	if OnlineSessionCount() != 0 {
		t.Fatalf("结束后注册表应为空: %d", OnlineSessionCount())
	}
	detail, err := svc.Get(live.SessionID)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if strings.Compare(detail.Status, bastiondata.SessionStatusClosed) != 0 || detail.EndAt == 0 || detail.Online {
		t.Fatalf("结束信息未回写: %+v", detail)
	}
	if strings.Compare(detail.CloseBy, bastiondata.CloseBySelf) != 0 {
		t.Fatalf("结束方式未回写: %+v", detail)
	}
	// 重复结束是幂等的（会话记录仍在）
	if err := svc.Finish(live.SessionID, bastiondata.CloseBySelf, ``); err != nil {
		t.Fatalf("重复结束应幂等: %v", err)
	}
	// 会话记录不存在
	if err := svc.Finish("not-exist", bastiondata.CloseBySelf, ``); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("不存在会话应返回 ErrSessionNotFound: %v", err)
	}
	if err := svc.Finish(``, bastiondata.CloseBySelf, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空会话号应返回 ErrInvalidInput: %v", err)
	}
}

func TestSessionFinishRecordsReplay(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)
	startSessionRecorder(live, 24, 80)
	live.WriteOutput([]byte("hello world\n"))
	if live.Recorder() == nil {
		t.Fatal("应创建录制器")
	}

	if err := svc.Finish(live.SessionID, bastiondata.CloseBySelf, ""); err != nil {
		t.Fatalf("结束会话失败: %v", err)
	}
	rel, err := svc.ReplayPath(live.SessionID)
	if err != nil {
		t.Fatalf("应记录录制路径: %v", err)
	}
	rc, err := ReplayStoreInstance().Open(rel)
	if err != nil {
		t.Fatalf("录制文件应可打开: %v", err)
	}
	defer func() { _ = rc.Close() }()
	buf := make([]byte, 4)
	if n, _ := rc.Read(buf); n == 0 {
		t.Fatal("录制文件不应为空")
	}
	detail, _ := svc.Get(live.SessionID)
	if !detail.HasReplay || detail.ReplaySize <= 0 {
		t.Fatalf("视图应带录制信息: %+v", detail)
	}
}

func TestSessionReplayMissing(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)
	_ = svc.Finish(live.SessionID, bastiondata.CloseBySelf, "")

	if _, err := svc.ReplayPath(live.SessionID); !errors.Is(err, ErrReplayNotFound) {
		t.Fatalf("无录制应返回 ErrReplayNotFound: %v", err)
	}
	if _, err := svc.ReplayPath("missing"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("不存在的会话应返回 ErrSessionNotFound: %v", err)
	}
	if _, err := svc.Get("missing"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("详情查询不存在的会话应返回 ErrSessionNotFound: %v", err)
	}
}

func TestSessionForceClose(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)

	if err := svc.ForceClose(live.SessionID); err != nil {
		t.Fatalf("强制下线失败: %v", err)
	}
	select {
	case <-live.Closed():
	default:
		t.Fatal("强制下线应投递关闭信号")
	}
	if strings.Compare(live.CloseReason(), bastiondata.CloseByAdmin) != 0 {
		t.Fatalf("结束方式应为 admin: %q", live.CloseReason())
	}
	// 收尾后（已不在线）再次强制下线 → 会话已结束
	if err := svc.Finish(live.SessionID, bastiondata.CloseByAdmin, ""); err != nil {
		t.Fatalf("收尾失败: %v", err)
	}
	if err := svc.ForceClose(live.SessionID); !errors.Is(err, ErrSessionOffline) {
		t.Fatalf("已结束会话应返回 ErrSessionOffline: %v", err)
	}
	if err := svc.ForceClose("missing"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("不存在的会话应返回 ErrSessionNotFound: %v", err)
	}
	if err := svc.ForceClose(``); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空会话号应返回 ErrInvalidInput: %v", err)
	}
}

func TestSessionCloseStaleOnline(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)

	// 模拟进程重启：内存注册表清空，数据库仍残留 online
	onlineSessions.Reset()
	svc.CloseStaleOnline()

	detail, err := svc.Get(live.SessionID)
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if strings.Compare(detail.Status, bastiondata.SessionStatusClosed) != 0 || strings.Compare(detail.CloseBy, bastiondata.CloseByError) != 0 {
		t.Fatalf("残留在线会话应被置为异常结束: %+v", detail)
	}
	if OnlineSessionCount() != 0 {
		t.Fatalf("清理后注册表应为空: %d", OnlineSessionCount())
	}
}

func TestSessionListKeywordFilter(t *testing.T) {
	newBastionTestDB(t)
	svc := NewSessionService()
	live := openTestSession(t, svc)
	_ = svc.Finish(live.SessionID, bastiondata.CloseBySelf, "")

	rows, total, err := svc.List(&bastiondata.SessionQuery{Keyword: "web-1"})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("关键字过滤异常: total=%d err=%v", total, err)
	}
	rows, total, err = svc.List(&bastiondata.SessionQuery{Keyword: "不存在"})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("无匹配应返回空: total=%d err=%v", total, err)
	}
	// nil 查询走默认分页
	if _, total, err = svc.List(nil); err != nil || total != 1 {
		t.Fatalf("nil 查询异常: total=%d err=%v", total, err)
	}
}
