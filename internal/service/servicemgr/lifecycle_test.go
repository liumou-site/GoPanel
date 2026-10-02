package servicemgr

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"

	servicemgrdata "cnb.cool/liumou.site/GoPanel/internal/model/servicemgr"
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
	s := &Service{
		Timeout:   time.Second,
		runFn:     r.run,
		systemdFn: func() bool { return systemd },
		// 默认隔离真实 Docker 守护进程：路由测试显式注入容器清单
		listFn: func() []container.Summary { return nil },
	}
	return s
}

// containerSummary 构造容器清单条目
func containerSummary(id, image, state string) container.Summary {
	return container.Summary{
		ID:    id,
		Names: []string{`/` + id},
		Image: image,
		State: container.ContainerState(state),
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
	// ⚠️ 注入空容器列表：ActionByUnit 是「unit 直达」入口，不走容器路由，
	//    测试也绝不允许触达真实 Docker 守护进程（曾误停本机容器）
	s.listFn = func() []container.Summary { return nil }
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

// ---------- 容器形态路由（systemctl 必不可达容器服务） ----------

// openrestyRunning 容器清单：运行中的 1Panel OpenResty 容器
func openrestyRunning() []container.Summary {
	return []container.Summary{containerSummary(`orv1`, `1panel/openresty:1.31.1`, `running`)}
}

// TestActionDockerServiceRoutesToContainer 容器形态服务的生命周期操作必须走
// Docker（systemctl enable openresty.service 对容器服务必然判红——线上实测）。
func TestActionDockerServiceRoutesToContainer(t *testing.T) {
	r := &execRecorder{}
	s := newTestService(r, true)
	s.listFn = openrestyRunning

	var gotID, gotAction string
	hookContainerLifecycle = func(id, action string) error {
		gotID, gotAction = id, action
		return nil
	}
	hookContainerSetRestart = func(id string, enabled bool) error { return nil }
	t.Cleanup(func() {
		hookContainerLifecycle = nil
		hookContainerSetRestart = nil
	})

	// restart → 容器重启，systemd 零调用
	if err := s.Action(`openresty`, `restart`); err != nil {
		t.Fatalf("容器服务 restart 应走容器: %v", err)
	}
	if gotID != `orv1` || gotAction != `restart` {
		t.Fatalf("应调用容器重启，实际 id=%s action=%s", gotID, gotAction)
	}
	if len(r.calls) != 0 {
		t.Fatalf("容器服务不得触碰 systemctl，实际 %v", r.calls)
	}

	// reload → 容器语义等价 restart（容器无热重载）
	if err := s.Action(`openresty`, `reload`); err != nil {
		t.Fatalf("容器服务 reload 应映射 restart: %v", err)
	}
	if gotAction != `restart` {
		t.Fatalf("reload 应映射为 restart，实际 %s", gotAction)
	}
}

// TestActionDockerEnableDisableMapsToRestartPolicy enable / disable 映射为
// 容器重启策略（always / no）——容器「开机自启」的语义
func TestActionDockerEnableDisableMapsToRestartPolicy(t *testing.T) {
	r := &execRecorder{}
	s := newTestService(r, true)
	s.listFn = openrestyRunning

	type policyCall struct {
		id      string
		enabled bool
	}
	var calls []policyCall
	hookContainerSetRestart = func(id string, enabled bool) error {
		calls = append(calls, policyCall{id, enabled})
		return nil
	}
	t.Cleanup(func() { hookContainerSetRestart = nil })

	if err := s.Action(`openresty`, `enable`); err != nil {
		t.Fatalf("enable 应设置重启策略: %v", err)
	}
	if len(calls) != 1 || !calls[0].enabled {
		t.Fatalf("enable 应置 always，实际 %+v", calls)
	}
	if err := s.Action(`openresty`, `disable`); err != nil {
		t.Fatalf("disable 应设置重启策略: %v", err)
	}
	if len(calls) != 2 || calls[1].enabled {
		t.Fatalf("disable 应置 no，实际 %+v", calls)
	}
	if len(r.calls) != 0 {
		t.Fatalf("enable/disable 不得触碰 systemctl，实际 %v", r.calls)
	}
}

// TestStatusContainerReportsAutoStart 容器服务的 Enabled 来自重启策略
// （此前恒为 false，容器实际自启却显示「未配置开机自启」——线上实测）
func TestStatusContainerReportsAutoStart(t *testing.T) {
	s := newTestService(&execRecorder{}, true)
	s.listFn = openrestyRunning

	hookContainerRestartPolicy = func(id string) (string, error) {
		return restartPolicyAlways, nil
	}
	t.Cleanup(func() { hookContainerRestartPolicy = nil })

	st := s.Status(`openresty`)
	if st == nil || !st.Enabled {
		t.Fatalf("重启策略 always 的容器应显示已配置开机自启，实际 %+v", st)
	}
	if !st.Running {
		t.Fatalf("运行中容器 Running 应为 true，实际 %+v", st)
	}
}

// TestStatusContainerReportsRestartPolicy 容器状态按 restart 参数值展示：
// statusFromContainer 应把重启策略原始值回填到 Container.RestartPolicy，
// 并由其推导 Enabled（always / unless-stopped 视为自启）。
func TestStatusContainerReportsRestartPolicy(t *testing.T) {
	cases := []struct {
		policy  string
		enabled bool
	}{
		{`always`, true},
		{`unless-stopped`, true},
		{`on-failure`, false},
		{`no`, false},
	}
	for _, tc := range cases {
		policy := tc.policy
		hookContainerRestartPolicy = func(id string) (string, error) { return policy, nil }
		cinfo := &servicemgrdata.ContainerInfo{ID: `orv1`, Name: `openresty`, State: `running`}
		got := (&Service{}).statusFromContainer(
			&servicemgrdata.Status{Name: `openresty`, Container: cinfo},
			cinfo,
		)
		hookContainerRestartPolicy = nil
		if got.Container.RestartPolicy != policy {
			t.Errorf("policy=%s：RestartPolicy 应回填 %q，实际 %q", policy, policy, got.Container.RestartPolicy)
		}
		if got.Enabled != tc.enabled {
			t.Errorf("policy=%s：Enabled 应为 %v，实际 %v", policy, tc.enabled, got.Enabled)
		}
	}
}
