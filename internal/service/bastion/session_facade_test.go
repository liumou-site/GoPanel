package bastion

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	bastiondata "cnb.cool/liumou178/GoPanel/internal/model/bastion"
)

// failingReplayStore 用于验证「录制不可用时降级为不录制，不阻断会话」。
type failingReplayStore struct{}

func (failingReplayStore) Create(string, time.Time) (io.WriteCloser, string, error) {
	return nil, ``, errors.New(`磁盘不可写`)
}
func (failingReplayStore) Open(string) (io.ReadCloser, error) { return nil, errors.New(`不可用`) }
func (failingReplayStore) Delete(string) error                { return nil }

func TestBastionSessionFacade(t *testing.T) {
	newBastionTestDB(t)
	live := openTestSession(t, SessionSvc)

	// 在线列表（内存）
	online := BastionSessionOnline()
	if len(online) != 1 || strings.Compare(online[0].SessionId, live.SessionID) != 0 {
		t.Fatalf("包级在线列表不正确: %+v", online)
	}
	if _, ok := OnlineSession(live.SessionID); !ok {
		t.Fatal("OnlineSession 应命中在线会话")
	}
	if list := OnlineSessionList(); len(list) != 1 {
		t.Fatalf("OnlineSessionList 长度不正确: %d", len(list))
	}
	// 历史列表
	rows, total, err := BastionSessionList(&bastiondata.SessionQuery{})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("包级历史列表不正确: total=%d err=%v", total, err)
	}
	// 详情
	detail, err := BastionSessionGet(live.SessionID)
	if err != nil || strings.Compare(detail.SessionId, live.SessionID) != 0 {
		t.Fatalf("包级详情不正确: %+v err=%v", detail, err)
	}
	// 强制下线
	if err := BastionSessionClose(live.SessionID); err != nil {
		t.Fatalf("包级强制下线失败: %v", err)
	}
	select {
	case <-live.Closed():
	default:
		t.Fatal("包级强制下线应投递关闭信号")
	}
	// 收尾后再取录制路径 → 无录制
	if err := SessionSvc.Finish(live.SessionID, bastiondata.CloseByAdmin, ``); err != nil {
		t.Fatalf("收尾失败: %v", err)
	}
	if _, err := BastionSessionReplayPath(live.SessionID); !errors.Is(err, ErrReplayNotFound) {
		t.Fatalf("无录制应返回 ErrReplayNotFound: %v", err)
	}
	// 启动清理与引导
	BastionCloseStaleSessions()
	if OnlineSessionCount() != 0 {
		t.Fatalf("清理后在线会话应为 0: %d", OnlineSessionCount())
	}
	BastionBootstrap()
}

func TestStartSessionRecorderDegradesWhenStoreFails(t *testing.T) {
	orig := ReplayStoreInstance()
	SetReplayStore(failingReplayStore{})
	t.Cleanup(func() { SetReplayStore(orig) })

	live := NewLiveSession("degrade-1", &SessionOpenInput{HostUuid: "0192d3e4-0000-7000-8000-000000000001"})
	startSessionRecorder(live, 24, 80)
	if live.Recorder() != nil {
		t.Fatal("录制存储不可用时不应绑定录制器")
	}
	// 无录制器时输出仍应正常分发（不 panic、不阻断终端）
	sent := 0
	live.AddMonitor("k", func([]byte) error {
		sent++
		return nil
	})
	live.WriteOutput([]byte("still works"))
	if sent != 1 {
		t.Fatalf("无录制器时输出应正常分发: %d", sent)
	}
}
