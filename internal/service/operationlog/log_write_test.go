package operationlog

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	ngingdata "cnb.cool/liumou178/GoPanel/internal/model/nging"
	"cnb.cool/liumou178/GoPanel/internal/model/operationlog"
)

// fakeRepo 记录写入的实体（不依赖数据库）。
type fakeRepo struct {
	mu   sync.Mutex
	rows []*ngingdata.OperationLog
	err  error
}

func (f *fakeRepo) Add(m *ngingdata.OperationLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.rows = append(f.rows, m)
	return nil
}

func (f *fakeRepo) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.rows)
}

func newTestService() (*Service, *fakeRepo) {
	r := &fakeRepo{}
	s := &Service{repo: r, enabled: true}
	return s, r
}

func TestWriteFillsFields(t *testing.T) {
	s, r := newTestService()
	s.Write(Entry{
		Method: `post`, Path: `/api/proxy/update`, Status: 201,
		IP: `10.0.0.9`, UserAgent: `ua`, Message: `ok`, CostMs: 12,
	})
	if r.count() != 1 {
		t.Fatalf("应写入 1 条，实际 %d", r.count())
	}
	m := r.rows[0]
	if strings.Compare(m.Category, ngingdata.OperationCategoryWrite) != 0 {
		t.Errorf("分类默认应为 write，实际 %q", m.Category)
	}
	if strings.Compare(m.Action, ngingdata.OperationActionUnspecified) != 0 {
		t.Errorf("动作默认应为 other，实际 %q", m.Action)
	}
	if strings.Compare(m.Method, `POST`) != 0 {
		t.Errorf("方法应转大写，实际 %q", m.Method)
	}
	if strings.Compare(m.Success, `Y`) != 0 {
		t.Errorf("201 应记成功，实际 %q", m.Success)
	}
	if strings.Compare(m.Day, ``) == 0 || m.Created == 0 {
		t.Errorf("日期与创建时间必须补齐: day=%q created=%d", m.Day, m.Created)
	}
}

func TestWriteFailureFlag(t *testing.T) {
	s, r := newTestService()
	s.Write(Entry{Method: `DELETE`, Path: `/api/proxy/1`, Status: 500})
	if strings.Compare(r.rows[0].Success, `N`) != 0 {
		t.Errorf("500 应记失败，实际 %q", r.rows[0].Success)
	}
}

func TestWriteTruncatesLongFields(t *testing.T) {
	s, r := newTestService()
	long := strings.Repeat(`路径`, 200) // 字节数远超列宽
	s.Write(Entry{Method: `POST`, Path: long, UserAgent: strings.Repeat(`a`, 400),
		Message: strings.Repeat(`说明`, 300), Status: 200})
	m := r.rows[0]
	if len(m.Path) > operationlog.MaxPathLen || len(m.UserAgent) > operationlog.MaxUALen ||
		len(m.Message) > operationlog.MaxMsgLen {
		t.Errorf("超长字段未截断: path=%d ua=%d msg=%d", len(m.Path), len(m.UserAgent), len(m.Message))
	}
	if !strings.HasPrefix(m.Message, `说明`) || strings.HasSuffix(m.Message, "\uFFFD") {
		t.Errorf("截断破坏了 UTF-8: %q", m.Message[len(m.Message)-6:])
	}
}

func TestRecordSkippedWhenDisabled(t *testing.T) {
	s, r := newTestService()
	s.SetEnabled(false)
	if s.Enabled() {
		t.Fatal("开关未生效")
	}
	// Record 走开关判定；Write 是「已决定记录」的同步入口，不受开关影响
	s.Record(Entry{Method: `POST`, Path: `/api/x`, Status: 200})
	waitRows(t, r, 0)
}

// waitRows 等待异步写入收敛到期望条数（Record 在独立 goroutine 落库）。
func waitRows(t *testing.T, r *fakeRepo, want int) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if r.count() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("期望 %d 条异步写入，实际 %d", want, r.count())
}

func TestWriteRepoErrorDoesNotPanic(t *testing.T) {
	s, r := newTestService()
	r.err = errors.New("db down")
	s.Write(Entry{Method: `POST`, Path: `/api/x`, Status: 200})
}

func TestSuccessFlag(t *testing.T) {
	cases := map[int]string{200: `Y`, 204: `Y`, 302: `Y`, 400: `N`, 401: `N`, 500: `N`}
	for status, want := range cases {
		if got := successFlag(status); strings.Compare(got, want) != 0 {
			t.Errorf("status=%d 期望 %q，实际 %q", status, want, got)
		}
	}
}

// TestCloseWaitsAsyncWrites 收尾后不再接收新写入，且已登记的写入先落库。
//
// 这是「测试之间串库」那条坑的守卫：关库必须发生在异步写完之后，
// 否则症状会报在与日志毫不相干的业务断言上（disk I/O error / no such table）。
func TestCloseWaitsAsyncWrites(t *testing.T) {
	s, r := newTestService()
	s.Record(Entry{Method: `POST`, Path: `/api/x`, Status: 200})
	s.Close()
	if r.count() != 1 {
		t.Fatalf("Close 应等落库完成，实际 %d 条", r.count())
	}
	// 收尾之后的新写入直接放弃（不再起 goroutine 去碰可能已关闭的库）
	s.Record(Entry{Method: `POST`, Path: `/api/y`, Status: 200})
	time.Sleep(50 * time.Millisecond)
	if r.count() != 1 {
		t.Fatalf("Close 之后不应再写入，实际 %d 条", r.count())
	}
}

// TestCloseIdempotent 重复 Close 不 panic、不重复等待。
func TestCloseIdempotent(t *testing.T) {
	s, _ := newTestService()
	s.Close()
	s.Close()
}
