// store_network_choice_test.go 安装向导的网络选择：默认引擎网络 / gopanel-net / 自选网络。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

func TestApplyStoreNetworkChoice(t *testing.T) {
	official := StoreNetwork{Name: OfficialStoreNetworkName, External: true, Official: true}
	author := StoreNetwork{Name: `app-net`, External: true, Service: `demo`, StaticIP: `10.1.1.5`}
	cases := []struct {
		name    string
		network string
		nets    []StoreNetwork
		want    []string
	}{
		{name: `空剥离 official`, network: ``, nets: []StoreNetwork{official}, want: nil},
		{name: `空保留作者声明`, network: ``, nets: []StoreNetwork{author}, want: []string{`app-net`}},
		{name: `gopanel-net 保留`, network: OfficialStoreNetworkName, nets: []StoreNetwork{official}, want: []string{OfficialStoreNetworkName}},
		{name: `自选网络追加`, network: `backend`, nets: []StoreNetwork{official}, want: []string{`backend`}},
		{name: `作者声明忽略自选同名系统网络`, network: `app-net`, nets: []StoreNetwork{author}, want: []string{`app-net`}},
		{name: `作者声明忽略自选其它系统网络`, network: `backend`, nets: []StoreNetwork{author}, want: []string{`app-net`}},
		{name: `作者声明剥离官方默认网络`, network: `backend`, nets: []StoreNetwork{official, author}, want: []string{`app-net`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := applyStoreNetworkChoice(tc.nets, tc.network)
			if len(got) != len(tc.want) {
				t.Fatalf("应得到 %d 条声明，实际 %d: %+v", len(tc.want), len(got), got)
			}
			for i, want := range tc.want {
				if strings.Compare(got[i].Name, want) != 0 {
					t.Fatalf("第 %d 条应为 %s，实际 %s", i, want, got[i].Name)
				}
			}
		})
	}
}

// networkChoiceSpecTOML 模拟同步期已补写 gopanel-net 的官方应用描述
const networkChoiceSpecTOML = `
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
version = "1.0.0"
category = "工具"
compose = "services:\n  demo:\n    image: demo:latest\n"

[[networks]]
name = "gopanel-net"
external = true
official = true
`

// TestBuildInstallPlanNetworkChoice 计划阶段的编排随网络选择变化
func TestBuildInstallPlanNetworkChoice(t *testing.T) {
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: networkChoiceSpecTOML}
	build := func(network string) string {
		plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
			Ident: `demo`, Network: network,
		})
		if err != nil {
			t.Fatalf("生成安装计划失败: %v", err)
		}
		return plan.Compose
	}

	// 默认：引擎默认网络，不注入 gopanel-net
	def := build(``)
	if strings.Contains(def, `gopanel-net`) || strings.Contains(def, `networks:`) {
		t.Fatalf("默认网络不应注入自定义网络:\n%s", def)
	}

	// gopanel-net：external 引用并接入服务
	gpn := build(OfficialStoreNetworkName)
	if !strings.Contains(gpn, `gopanel-net`) || !strings.Contains(gpn, `external: true`) {
		t.Fatalf("选择 gopanel-net 应注入 external 声明:\n%s", gpn)
	}
	if !strings.Contains(gpn, `demo:`) || !strings.Contains(gpn, `gopanel-net: null`) &&
		!strings.Contains(gpn, `gopanel-net: {}`) {
		t.Fatalf("服务应接入 gopanel-net:\n%s", gpn)
	}

	// 自选网络：external 引用，且不再出现 gopanel-net；已有作者网络时忽略自选
	custom := build(`backend`)
	if strings.Contains(custom, `gopanel-net`) {
		t.Fatalf("改选其它网络后不应保留 gopanel-net:\n%s", custom)
	}
	if !strings.Contains(custom, `backend`) || !strings.Contains(custom, `external: true`) {
		t.Fatalf("自选网络应注入 external 声明:\n%s", custom)
	}
}

// authorNetworkSpecTOML 模拟应用自己声明了 [[networks]] 的描述
const authorNetworkSpecTOML = `
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
version = "1.0.0"
category = "工具"
compose = "services:\n  backend:\n    image: demo:latest\n  frontend:\n    image: web:latest\n"

[[networks]]
name = "app-net"
subnet = "10.202.0.0/24"
attach_all = true
service = "backend"
static_ip = "10.202.0.10"
aliases = ["api"]

[[networks]]
name = "app-net"
service = "frontend"
aliases = ["web"]
`

// TestBuildInstallPlanAuthorNetworkIgnoresSystemChoice 应用注册了网络时，
// 即使请求带了系统网络选择，也只使用应用网络并按 external 引用。
func TestBuildInstallPlanAuthorNetworkIgnoresSystemChoice(t *testing.T) {
	stubVersionTags(t, nil, errTestVersionTags{})
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: authorNetworkSpecTOML}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident: `demo`, Network: `backend`,
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	doc := unmarshalCompose(t, plan.Compose)
	declared, _ := doc[`networks`].(map[string]any)
	if len(declared) != 1 {
		t.Fatalf("只应声明应用注册的网络，不应追加系统网络: %+v", declared)
	}
	decl, _ := declared[`app-net`].(map[string]any)
	if decl[`external`] != true || decl[`name`] != `app-net` {
		t.Fatalf("应用网络应按 external + name 引用: %+v", decl)
	}
	if _, has := declared[`backend`]; has {
		t.Fatalf("系统网络选择不应出现在编排里: %+v", declared)
	}
	services, _ := doc[`services`].(map[string]any)
	backend, _ := services[`backend`].(map[string]any)
	holder, _ := backend[`networks`].(map[string]any)
	opts, _ := holder[`app-net`].(map[string]any)
	if opts[`ipv4_address`] != `10.202.0.10` {
		t.Fatalf("固定 IP 应保留: %+v", opts)
	}
}
