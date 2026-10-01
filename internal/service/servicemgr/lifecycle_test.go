package servicemgr

import (
	"errors"
	"strings"
	"testing"
	"time"

	"cnb.cool/liumou.site/GoPanel/internal/service/gcsexec"
)

// lifecycle_test.go 生命周期操作白名单校验与 systemd 调用编排测试。
// 命令执行与 systemd 探测均经注入点模拟，测试不触碰真实环境。

// execRecorder 记录命令调用并可编排各次执行的输出/错误。
type execRecorder struct {
	calls   [][]string // 每次调用的 [name, args...]
	results []gcsexec.Result
}

func (r *execRecorder) run(_ int, name string, args ...string) gcsexec.Result {
	call := append([]string{name}, args...)
	r.calls = append(r.calls, call)
	if len(r.results) == 0 {
		return gcsexec.Result{}
	}
	res := r.results[0]
	r.results = r.results[1:]
	return res
}

func newTestService(r *execRecorder, systemd bool) *Service {
	return &Service{
		Timeout:   time.Second,
		runFn:     r.run,
		systemdFn: func() bool { return systemd },
	}
}

func TestActionRejectsUnknownService(t *testing.T) {
	s := newTestService(&execRecorder{}, true)
	if err := s.Action(`not-in-catalog`, `start`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("清单外服务应返回 ErrNotFound: %v", err)
	}
	if err := s.ActionByUnit(`unknown.service`, `start`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("清单外 unit 应返回 ErrNotFound: %v", err)
	}
}

func TestActionRejectsInvalidAction(t *testing.T) {
	s := newTestService(&execRecorder{}, true)
	err := s.Action(`nginx`, `reboot`)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非白名单操作应返回 ErrInvalidInput: %v", err)
	}
	if !strings.Contains(err.Error(), `reboot`) {
		t.Fatalf("错误信息应包含非法操作名: %v", err)
	}
}

func TestActionRequiresSystemd(t *testing.T) {
	s := newTestService(&execRecorder{}, false)
	if err := s.Action(`nginx`, `start`); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("无 systemd 环境应返回 ErrNotAvailable: %v", err)
	}
}

func TestActionRunsSystemctlWithUnit(t *testing.T) {
	r := &execRecorder{results: []gcsexec.Result{{Output: ``, Err: nil}}}
	s := newTestService(r, true)
	if err := s.Action(`nginx`, `start`); err != nil {
		t.Fatalf("start 应成功: %v", err)
	}
	// unit 文件不存在时回退主 unit 名
	want := []string{`systemctl`, `start`, `nginx.service`}
	if len(r.calls) != 1 || strings.Join(r.calls[0], ` `) != strings.Join(want, ` `) {
		t.Fatalf("systemctl 调用参数不符: %v", r.calls)
	}
}

func TestActionReloadFallsBackToRestart(t *testing.T) {
	// reload 失败 → 自动回退 restart
	r := &execRecorder{results: []gcsexec.Result{
		{Output: `reload failed`, Err: errors.New(`exit 1`)},
		{Output: ``, Err: nil},
	}}
	s := newTestService(r, true)
	if err := s.Action(`nginx`, `reload`); err != nil {
		t.Fatalf("reload 失败应回退 restart 成功: %v", err)
	}
	if len(r.calls) != 2 || r.calls[0][1] != `reload` || r.calls[1][1] != `restart` {
		t.Fatalf("调用序列应为 reload → restart: %v", r.calls)
	}
}

func TestActionBothAttemptsFail(t *testing.T) {
	// reload 与 restart 全部失败 → 返回最后一次错误
	r := &execRecorder{results: []gcsexec.Result{
		{Output: `hot reload unsupported`, Err: errors.New(`exit 1`)},
		{Output: `restart failed`, Err: errors.New(`exit 1`)},
	}}
	s := newTestService(r, true)
	err := s.Action(`nginx`, `reload`)
	if err == nil || !strings.Contains(err.Error(), `restart failed`) {
		t.Fatalf("应返回末次失败详情: %v", err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("重试应为两次: %v", r.calls)
	}
}

func TestActionByUnitDirect(t *testing.T) {
	r := &execRecorder{}
	s := newTestService(r, true)
	// mysql 清单含 mysql.service unit，可直达
	if err := s.ActionByUnit(`mysql.service`, `stop`); err != nil {
		t.Fatalf("清单内 unit 应可直达: %v", err)
	}
	if len(r.calls) != 1 || r.calls[0][1] != `stop` {
		t.Fatalf("stop 调用不符: %v", r.calls)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{``, `  `, `x`}, `x`},
		{[]string{}, ``},
		{[]string{`a`, `b`}, `a`},
	}
	for _, tc := range cases {
		if got := firstNonEmpty(tc.in...); got != tc.want {
			t.Errorf("firstNonEmpty(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
