package container

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/liumou178/GoPanel/internal/config"
	containerdata "cnb.cool/liumou178/GoPanel/internal/model/container"
	containerrepo "cnb.cool/liumou178/GoPanel/internal/repository/container"
	"cnb.cool/liumou178/GoPanel/internal/store"

	mobycontainer "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

// newEgressDB 为服务层测试准备独立的 SQLite 策略库。
func newEgressDB(t *testing.T) {
	t.Helper()
	db, err := store.Open(config.DB{Type: `sqlite`, Database: filepath.Join(t.TempDir(), `egress.db`)})
	if err != nil {
		t.Fatalf(`打开数据库失败: %v`, err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		store.SetDefault(nil)
	})
	store.SetDefault(db)
	if err := store.Migrate(db); err != nil {
		t.Fatalf(`迁移数据库失败: %v`, err)
	}
}

// egressInspectSpec 构造测试用容器检查结果的输入。
type egressInspectSpec struct {
	id        string
	name      string
	running   bool
	networkID string
	ipv4      string
	pid       int
}

// egressInspect 构造容器检查结果；networkID 为空表示容器未挂网络。
// 运行中的容器默认给一个非零 PID，非 Docker 引擎需要用它进入 netns。
func egressInspect(spec egressInspectSpec) *mobycontainer.InspectResponse {
	networks := map[string]*network.EndpointSettings{}
	if strings.Compare(spec.networkID, ``) != 0 {
		ep := &network.EndpointSettings{NetworkID: spec.networkID}
		if strings.Compare(spec.ipv4, ``) != 0 {
			ep.IPAddress = netip.MustParseAddr(spec.ipv4)
		}
		networks[`bridge`] = ep
	}
	pid := spec.pid
	if spec.running && pid == 0 {
		pid = 4242
	}
	return &mobycontainer.InspectResponse{
		ID:         spec.id,
		Name:       `/` + spec.name,
		State:      &mobycontainer.State{Running: spec.running, Pid: pid},
		HostConfig: &mobycontainer.HostConfig{NetworkMode: `bridge`},
		NetworkSettings: &mobycontainer.NetworkSettings{
			Networks: networks,
		},
	}
}

func mountEgressInspect(f *fakeEngine, ref string, inspect *mobycontainer.InspectResponse) {
	f.handleJSON(`GET`, `/containers/`+ref+`/json`, 200, inspect)
}

func mountEgressNetwork(f *fakeEngine, id, driver string) {
	f.handleJSON(`GET`, `/networks/`+id, 200, network.Inspect{Name: id, Driver: driver})
}

// TestEgressPolicyRef 有当前容器 ID 时优先按 ID 定位，否则回退名称。
func TestEgressPolicyRef(t *testing.T) {
	if got := egressPolicyRef(containerdata.EgressPolicy{ContainerID: ` cid `, ContainerName: `web`}); strings.Compare(got, `cid`) != 0 {
		t.Fatalf(`应优先使用容器 ID: %q`, got)
	}
	if got := egressPolicyRef(containerdata.EgressPolicy{ContainerID: `  `, ContainerName: `web`}); strings.Compare(got, `web`) != 0 {
		t.Fatalf(`无 ID 时应回退名称: %q`, got)
	}
}

// TestEnsureEgressSupported 只允许具备独立网络命名空间的容器；网络驱动校验仅 Docker 执行。
func TestEnsureEgressSupported(t *testing.T) {
	base := egressInspect(egressInspectSpec{id: `c1`, name: `web`, running: true, networkID: `n1`, ipv4: `172.17.0.2`})
	cases := []struct {
		name    string
		inspect *mobycontainer.InspectResponse
		wantErr bool
	}{
		{`缺少 HostConfig`, &mobycontainer.InspectResponse{}, true},
		{`host 网络`, &mobycontainer.InspectResponse{HostConfig: &mobycontainer.HostConfig{NetworkMode: `host`}}, true},
		{`none 网络`, &mobycontainer.InspectResponse{HostConfig: &mobycontainer.HostConfig{NetworkMode: `none`}}, true},
		{`共享网络命名空间`, &mobycontainer.InspectResponse{HostConfig: &mobycontainer.HostConfig{NetworkMode: `container:other`}}, true},
		{`缺少 NetworkSettings`, &mobycontainer.InspectResponse{HostConfig: &mobycontainer.HostConfig{NetworkMode: `bridge`}}, true},
		{`未加入网络`, &mobycontainer.InspectResponse{
			HostConfig:      &mobycontainer.HostConfig{NetworkMode: `bridge`},
			NetworkSettings: &mobycontainer.NetworkSettings{Networks: map[string]*network.EndpointSettings{}},
		}, true},
		{`bridge 正常`, base, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (&Service{}).ensureEgressSupported(RuntimeTarget{Kind: `docker`}, nil, tc.inspect)
			if tc.wantErr {
				if !errors.Is(err, ErrEgressUnsupported) {
					t.Fatalf(`应返回 ErrEgressUnsupported，实际 %v`, err)
				}
				return
			}
			if err != nil {
				t.Fatalf(`正常 bridge 容器不应报错: %v`, err)
			}
		})
	}
}

// TestEgressSimpleHelpers 状态读取、名称规范化、端点判定与提示文案。
func TestEgressSimpleHelpers(t *testing.T) {
	if inspectRunning(&mobycontainer.InspectResponse{}) {
		t.Fatal(`State 为空时不应判定为运行中`)
	}
	if !inspectRunning(&mobycontainer.InspectResponse{State: &mobycontainer.State{Running: true}}) {
		t.Fatal(`Running=true 应判定为运行中`)
	}
	if got := egressContainerName(&mobycontainer.InspectResponse{Name: ` /web `}); strings.Compare(got, `web`) != 0 {
		t.Fatalf(`容器名称规范化异常: %q`, got)
	}
	if got := egressContainerName(&mobycontainer.InspectResponse{}); strings.Compare(got, ``) != 0 {
		t.Fatalf(`空名称应返回空串: %q`, got)
	}
	for endpoint, want := range map[string]bool{
		`unix:///var/run/docker.sock`: true,
		` UNIX:///tmp/docker.sock `:   true,
		`tcp://127.0.0.1:2375`:        false,
		``:                            false,
	} {
		if got := isLocalEgressEndpoint(endpoint); got != want {
			t.Fatalf(`isLocalEgressEndpoint(%q) = %v，期望 %v`, endpoint, got, want)
		}
	}
	if got := egressMessage(false, egressIPs{}); strings.Compare(got, `策略已保存，容器启动后自动生效`) != 0 {
		t.Fatalf(`停止容器提示异常: %q`, got)
	}
	if got := egressMessage(true, egressIPs{v4: []string{`10.0.0.1`}}); !strings.Contains(got, `仅按 IPv4`) {
		t.Fatalf(`纯 IPv4 提示异常: %q`, got)
	}
	if got := egressMessage(true, egressIPs{v4: []string{`10.0.0.1`}, v6: []string{`fd00::1`}}); !strings.Contains(got, `IPv4/IPv6`) {
		t.Fatalf(`双栈提示异常: %q`, got)
	}
}

// TestValidateEgressNetworks 只接受 bridge/nat 驱动，网络读取失败与缺失 ID 都要拒绝。
func TestValidateEgressNetworks(t *testing.T) {
	f := newFakeEngine(t)
	mountEgressNetwork(f, `n1`, `bridge`)
	mountEgressNetwork(f, `n2`, `nat`)
	mountEgressNetwork(f, `n3`, `overlay`)
	f.handleJSON(`GET`, `/networks/n4`, 500, map[string]string{`message`: `engine exploded`})
	cli, err := newClientAt(`unix://` + f.sock)
	if err != nil {
		t.Fatalf(`创建客户端失败: %v`, err)
	}
	defer func() { _ = cli.Close() }()

	cases := []struct {
		name    string
		inspect *mobycontainer.InspectResponse
		wantErr string
	}{
		{`缺少网络配置`, &mobycontainer.InspectResponse{}, `缺少网络配置`},
		{`网络缺少 ID`, &mobycontainer.InspectResponse{
			NetworkSettings: &mobycontainer.NetworkSettings{Networks: map[string]*network.EndpointSettings{
				`bridge`: {NetworkID: ``},
			}},
		}, `缺少 ID`},
		{`bridge`, egressInspect(egressInspectSpec{id: `c1`, name: `web`, running: true, networkID: `n1`}), ``},
		{`nat`, egressInspect(egressInspectSpec{id: `c1`, name: `web`, running: true, networkID: `n2`}), ``},
		{`overlay 拒绝`, egressInspect(egressInspectSpec{id: `c1`, name: `web`, running: true, networkID: `n3`}), `仅支持 bridge`},
		{`网络读取失败`, egressInspect(egressInspectSpec{id: `c1`, name: `web`, running: true, networkID: `n4`}), `读取网络`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEgressNetworks(context.Background(), cli, tc.inspect)
			if strings.Compare(tc.wantErr, ``) == 0 {
				if err != nil {
					t.Fatalf(`合法网络不应报错: %v`, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf(`错误应包含 %q，实际 %v`, tc.wantErr, err)
			}
			if strings.Compare(tc.wantErr, `仅支持 bridge`) == 0 && !errors.Is(err, ErrEgressUnsupported) {
				t.Fatalf(`驱动不支持应包装 ErrEgressUnsupported: %v`, err)
			}
		})
	}
}

// TestFillContainerEgress 按 (engine, container_name) 给全部引擎容器打标，空引擎按 Docker 兼容。
func TestFillContainerEgress(t *testing.T) {
	newEgressDB(t)
	repo := containerrepo.NewEgressRepo()
	for _, p := range []*containerdata.EgressPolicy{
		{Engine: `docker`, ContainerName: `web-a`, RuleTag: `tag-a`},
		{Engine: `docker`, ContainerName: `web-b`, RuleTag: `tag-b`},
		{Engine: `kiri`, ContainerName: `web-a`, RuleTag: `tag-k`},
	} {
		if err := repo.Upsert(p); err != nil {
			t.Fatalf(`写入策略失败: %v`, err)
		}
	}

	items := []ContainerItem{
		{Name: `web-a`, Engine: `docker`},
		{Name: `web-a`, Engine: `kiri`},
		{Name: `web-a`},                   // 空引擎按 Docker 默认处理
		{Name: `web-a`, Engine: `DOCKER`}, // 引擎大小写不敏感
		{Name: `web-b`, Engine: `docker`},
		{Name: `web-c`, Engine: `docker`},
	}
	(&Service{}).FillContainerEgress(items)
	want := []bool{true, true, true, true, true, false}
	for i, exp := range want {
		if items[i].EgressBlocked != exp {
			t.Fatalf(`items[%d].EgressBlocked = %v，期望 %v（%+v）`, i, items[i].EgressBlocked, exp, items[i])
		}
	}
}

// TestSetContainerEgressRunningContainer 运行中容器应实际下发规则并回显 applied=true。
func TestSetContainerEgressRunningContainer(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	logPath := installFakeFirewall(t, ``, ``)
	inspect := egressInspect(egressInspectSpec{id: `c-run`, name: `egress-run`, running: true, networkID: `n1`, ipv4: `172.17.0.2`})
	mountEgressInspect(f, `c-run`, inspect)
	mountEgressNetwork(f, `n1`, `bridge`)

	s := &Service{}
	status, err := s.SetContainerEgress(`c-run`, true)
	if err != nil {
		t.Fatalf(`运行中容器开启出站隔离不应报错: %v`, err)
	}
	if !status.Enabled || !status.Applied {
		t.Fatalf(`运行中容器应 enabled=true applied=true，实际 %+v`, status)
	}
	if !strings.Contains(status.Message, `IPv4`) {
		t.Fatalf(`运行中容器应提示按 IPv4 下发: %q`, status.Message)
	}
	policy, err := containerrepo.NewEgressRepo().Find(`docker`, `egress-run`)
	if err != nil || policy == nil {
		t.Fatalf(`策略应已落库: policy=%+v err=%v`, policy, err)
	}
	if strings.Compare(policy.IPv4, `172.17.0.2`) != 0 || strings.Compare(policy.RuleTag, egressRuleTag(`docker`, `egress-run`)) != 0 {
		t.Fatalf(`运行中容器策略字段异常: %+v`, policy)
	}
	found := false
	for _, line := range readFakeFirewallLog(t, logPath) {
		if strings.Contains(line, `-s 172.17.0.2/32`) && strings.Contains(line, `-j DROP`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf(`运行中容器应下发带容器 IP 的 DROP 规则: %v`, readFakeFirewallLog(t, logPath))
	}
}

// TestSetContainerEgressStoppedContainer 停止容器只落库、不写规则，启动后再生效；关闭时清库。
func TestSetContainerEgressStoppedContainer(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	inspect := egressInspect(egressInspectSpec{id: `c-egress`, name: `egress-demo`, running: false, networkID: `n1`})
	mountEgressInspect(f, `c-egress`, inspect)
	mountEgressNetwork(f, `n1`, `bridge`)

	s := &Service{}
	status, err := s.SetContainerEgress(` c-egress `, true)
	if err != nil {
		t.Fatalf(`开启出站隔离不应报错: %v`, err)
	}
	if !status.Enabled || status.Applied {
		t.Fatalf(`停止容器应 enabled=true applied=false，实际 %+v`, status)
	}
	if strings.Compare(status.Message, `策略已保存，容器启动后自动生效`) != 0 {
		t.Fatalf(`停止容器提示异常: %q`, status.Message)
	}
	policy, err := containerrepo.NewEgressRepo().Find(`docker`, `egress-demo`)
	if err != nil || policy == nil {
		t.Fatalf(`策略应已落库: policy=%+v err=%v`, policy, err)
	}
	if strings.Compare(policy.ContainerID, `c-egress`) != 0 || strings.Compare(policy.RuleTag, egressRuleTag(`docker`, `egress-demo`)) != 0 {
		t.Fatalf(`策略字段异常: %+v`, policy)
	}

	items := []ContainerItem{{Name: `egress-demo`, Engine: `docker`}}
	s.FillContainerEgress(items)
	if !items[0].EgressBlocked {
		t.Fatalf(`列表未回显出站隔离状态: %+v`, items[0])
	}

	status, err = s.SetContainerEgress(`c-egress`, false)
	if err != nil {
		t.Fatalf(`关闭出站隔离不应报错: %v`, err)
	}
	if status.Enabled || status.Applied {
		t.Fatalf(`关闭结果异常: %+v`, status)
	}
	if policy, err := containerrepo.NewEgressRepo().Find(`docker`, `egress-demo`); err != nil || policy != nil {
		t.Fatalf(`关闭后策略应删除: policy=%+v err=%v`, policy, err)
	}
}

// TestSetContainerEgressRejectsUnsupported 网络模式不支持或运行容器无 IP 时明确拒绝。
func TestSetContainerEgressRejectsUnsupported(t *testing.T) {
	t.Run(`空标识`, func(t *testing.T) {
		if _, err := (&Service{}).SetContainerEgress(`  `, true); err == nil {
			t.Fatal(`空容器标识应报错`)
		}
	})

	t.Run(`host 网络`, func(t *testing.T) {
		f := newFakeEngine(t)
		inspect := egressInspect(egressInspectSpec{id: `c-host`, name: `egress-host`, running: true, networkID: `n1`, ipv4: `172.17.0.2`})
		inspect.HostConfig.NetworkMode = `host`
		mountEgressInspect(f, `c-host`, inspect)
		_, err := (&Service{}).SetContainerEgress(`c-host`, true)
		if !errors.Is(err, ErrEgressUnsupported) {
			t.Fatalf(`host 网络应返回不支持: %v`, err)
		}
	})

	t.Run(`运行容器无 IP`, func(t *testing.T) {
		f := newFakeEngine(t)
		inspect := egressInspect(egressInspectSpec{id: `c-run`, name: `egress-run`, running: true, networkID: `n1`})
		mountEgressInspect(f, `c-run`, inspect)
		mountEgressNetwork(f, `n1`, `bridge`)
		_, err := (&Service{}).SetContainerEgress(`c-run`, true)
		if !errors.Is(err, ErrEgressUnsupported) {
			t.Fatalf(`运行中无 IP 应返回不支持: %v`, err)
		}
	})
}

// TestSyncContainerEgress 启动/重启后按策略重放；停止容器维持仅落库。
func TestSyncContainerEgress(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	repo := containerrepo.NewEgressRepo()
	policy := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `egress-demo`, ContainerID: `old-id`, RuleTag: ``,
	}
	if err := repo.Upsert(policy); err != nil {
		t.Fatalf(`写入策略失败: %v`, err)
	}
	inspect := egressInspect(egressInspectSpec{id: `c-egress`, name: `egress-demo`, running: false, networkID: `n1`})
	mountEgressInspect(f, `c-egress`, inspect)
	mountEgressNetwork(f, `n1`, `bridge`)

	(&Service{}).SyncContainerEgress(`c-egress`)
	got, err := repo.Find(`docker`, `egress-demo`)
	if err != nil || got == nil {
		t.Fatalf(`同步后策略应存在: policy=%+v err=%v`, got, err)
	}
	if strings.Compare(got.ContainerID, `c-egress`) != 0 {
		t.Fatalf(`同步后容器 ID 应更新: %+v`, got)
	}
	if strings.Compare(got.RuleTag, egressRuleTag(`docker`, `egress-demo`)) != 0 {
		t.Fatalf(`空备注应补成稳定规则备注: %+v`, got)
	}
}

// TestDropContainerEgressByID 容器删除后按当前 ID 清理策略，不做额外 inspect。
func TestDropContainerEgressByID(t *testing.T) {
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	repo := containerrepo.NewEgressRepo()
	policy := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `egress-demo`, ContainerID: `c-egress`,
		RuleTag: `gopanel-egress:old`,
	}
	if err := repo.Upsert(policy); err != nil {
		t.Fatalf(`写入策略失败: %v`, err)
	}
	(&Service{}).DropContainerEgressByID(`c-egress`)
	if got, err := repo.FindByContainerID(`c-egress`); err != nil || got != nil {
		t.Fatalf(`按 ID 清理后策略应删除: policy=%+v err=%v`, got, err)
	}
}

// TestDropContainerEgressNameFallback ID 找不到时通过 inspect 拿到名称再兜底清理。
func TestDropContainerEgressNameFallback(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	repo := containerrepo.NewEgressRepo()
	policy := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `egress-demo`, ContainerID: `old-id`,
		RuleTag: `gopanel-egress:old`,
	}
	if err := repo.Upsert(policy); err != nil {
		t.Fatalf(`写入策略失败: %v`, err)
	}
	mountEgressInspect(f, `new-ref`, egressInspect(egressInspectSpec{id: `new-id`, name: `egress-demo`, running: false, networkID: `n1`}))

	(&Service{}).DropContainerEgress(`new-ref`)
	if got, err := repo.Find(`docker`, `egress-demo`); err != nil || got != nil {
		t.Fatalf(`名称兜底清理后策略应删除: policy=%+v err=%v`, got, err)
	}
}

// TestRenameContainerEgress 改名迁移策略标识与规则备注，保持同一行。
func TestRenameContainerEgress(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	repo := containerrepo.NewEgressRepo()
	policy := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `egress-old`, ContainerID: `c-egress`,
		RuleTag: `gopanel-egress:old`,
	}
	if err := repo.Upsert(policy); err != nil {
		t.Fatalf(`写入策略失败: %v`, err)
	}
	inspect := egressInspect(egressInspectSpec{id: `c-new`, name: `egress-new`, running: false, networkID: `n1`})
	mountEgressInspect(f, `egress-new`, inspect)
	mountEgressNetwork(f, `n1`, `bridge`)

	(&Service{}).RenameContainerEgress(`c-egress`, `egress-new`)
	if old, err := repo.Find(`docker`, `egress-old`); err != nil || old != nil {
		t.Fatalf(`旧名称策略应迁移: policy=%+v err=%v`, old, err)
	}
	got, err := repo.Find(`docker`, `egress-new`)
	if err != nil || got == nil {
		t.Fatalf(`改名后策略应存在: policy=%+v err=%v`, got, err)
	}
	if strings.Compare(got.RuleTag, egressRuleTag(`docker`, `egress-new`)) != 0 || strings.Compare(got.ContainerID, `c-new`) != 0 {
		t.Fatalf(`改名后策略字段异常: %+v`, got)
	}
}

// TestReconcileContainerEgress 启动对账：合法 Docker 策略重放，非 Docker 策略跳过。
func TestReconcileContainerEgress(t *testing.T) {
	f := newFakeEngine(t)
	newEgressDB(t)
	installFakeFirewall(t, ``, ``)
	repo := containerrepo.NewEgressRepo()
	valid := &containerdata.EgressPolicy{
		Engine: `docker`, ContainerName: `egress-demo`, ContainerID: `old-id`,
		RuleTag: `gopanel-egress:old`,
	}
	other := &containerdata.EgressPolicy{
		Engine: `kiri`, ContainerName: `egress-demo`, ContainerID: `k-1`,
		RuleTag: `gopanel-egress:k`,
	}
	for _, p := range []*containerdata.EgressPolicy{valid, other} {
		if err := repo.Upsert(p); err != nil {
			t.Fatalf(`写入策略失败: %v`, err)
		}
	}
	mountEgressInspect(f, `old-id`, egressInspect(egressInspectSpec{id: `c-egress`, name: `egress-demo`, running: false, networkID: `n1`}))
	mountEgressNetwork(f, `n1`, `bridge`)

	(&Service{}).ReconcileContainerEgress()
	got, err := repo.Find(`docker`, `egress-demo`)
	if err != nil || got == nil {
		t.Fatalf(`对账后合法策略应保留: policy=%+v err=%v`, got, err)
	}
	if strings.Compare(got.ContainerID, `c-egress`) != 0 {
		t.Fatalf(`对账后容器 ID 应更新: %+v`, got)
	}
}
