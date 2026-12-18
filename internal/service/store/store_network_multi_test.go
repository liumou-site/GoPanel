// store_network_multi_test.go 自定义网络增强规范单测：
// 同网络多服务固定 IP、attach_all、aliases 与导出往返。
package service

import (
	"strings"
	"testing"
)

func TestNormalizeStoreNetworksMultiService(t *testing.T) {
	nets, err := normalizeStoreNetworks([]networkRaw{
		{
			Name: `nc-net`, Subnet: `10.202.0.0/24`, AttachAll: true,
			Service: `backend`, StaticIP: `10.202.0.10`,
			Aliases: []string{`api`, ` netconverge-backend `, `api`},
		},
		{Name: `nc-net`, Service: `frontend`, StaticIP: `10.202.0.11`, Aliases: []string{`web`}},
	})
	if err != nil {
		t.Fatalf("同网多服务声明应通过: %v", err)
	}
	if len(nets) != 2 {
		t.Fatalf("应展开为两条服务挂载: %+v", nets)
	}
	for i, n := range nets {
		if strings.Compare(n.Subnet, `10.202.0.0/24`) != 0 || strings.Compare(n.Driver, `bridge`) != 0 {
			t.Fatalf("第 %d 条应继承网络级配置: %+v", i, n)
		}
	}
	if !nets[0].AttachAll || nets[1].AttachAll {
		t.Fatalf("attach_all 只应保留在首条: %+v", nets)
	}
	if strings.Join(nets[0].Aliases, `,`) != `api,netconverge-backend` {
		t.Fatalf("别名应去空白去重保序: %+v", nets[0].Aliases)
	}
	if strings.Compare(nets[1].Service, `frontend`) != 0 || strings.Compare(nets[1].StaticIP, `10.202.0.11`) != 0 {
		t.Fatalf("第二个服务挂载不符: %+v", nets[1])
	}
}

func TestNormalizeStoreNetworksConflicts(t *testing.T) {
	cases := []struct {
		name string
		raw  []networkRaw
		want string
	}{
		{`同服务重复挂载`, []networkRaw{{Name: `a`, Service: `web`}, {Name: `a`, Service: `web`}}, `重复声明`},
		{`固定 IP 冲突`, []networkRaw{
			{Name: `a`, Subnet: `10.0.0.0/24`, Service: `web`, StaticIP: `10.0.0.5`},
			{Name: `a`, Service: `api`, StaticIP: `10.0.0.5`},
		}, `重复占用`},
		{`子网冲突`, []networkRaw{{Name: `a`, Subnet: `10.0.0.0/24`}, {Name: `a`, Subnet: `10.1.0.0/24`}}, `subnet 声明冲突`},
		{`别名缺服务`, []networkRaw{{Name: `a`, Aliases: []string{`api`}}}, `缺少 service`},
		{`非法别名`, []networkRaw{{Name: `a`, Service: `web`, Aliases: []string{`bad alias`}}}, `别名不合法`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := normalizeStoreNetworks(tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("应报错包含 %q，实际 %v", tc.want, err)
			}
		})
	}
}

func TestInjectStoreNetworksMultiServiceAttachAll(t *testing.T) {
	compose := `services:
  backend:
    image: app:1
  frontend:
    image: app:1
  worker:
    image: app:1
`
	nets, err := normalizeStoreNetworks([]networkRaw{
		{
			Name: `nc-net`, Subnet: `10.202.0.0/24`, AttachAll: true,
			Service: `backend`, StaticIP: `10.202.0.10`, Aliases: []string{`api`},
		},
		{Name: `nc-net`, Service: `frontend`, Aliases: []string{`web`}},
	})
	if err != nil {
		t.Fatalf("规范化失败: %v", err)
	}
	out, warnings, err := injectStoreNetworks(compose, nets)
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("不应有告警: %v", warnings)
	}
	doc := unmarshalCompose(t, out)
	declared, _ := doc[`networks`].(map[string]any)
	if len(declared) != 1 {
		t.Fatalf("同名网络顶层只应声明一次: %+v", declared)
	}
	decl, _ := declared[`nc-net`].(map[string]any)
	ipam, _ := decl[`ipam`].(map[string]any)
	if cfgs, _ := ipam[`config`].([]any); len(cfgs) != 1 {
		t.Fatalf("网络 ipam 配置缺失: %+v", decl)
	}
	services, _ := doc[`services`].(map[string]any)
	backend, _ := services[`backend`].(map[string]any)
	holder, _ := backend[`networks`].(map[string]any)
	opts, _ := holder[`nc-net`].(map[string]any)
	if opts[`ipv4_address`] != `10.202.0.10` {
		t.Fatalf("backend 固定 IP 未注入: %+v", holder)
	}
	if aliases, _ := opts[`aliases`].([]any); len(aliases) != 1 || aliases[0] != `api` {
		t.Fatalf("backend 别名未注入: %+v", opts)
	}
	frontend, _ := services[`frontend`].(map[string]any)
	fholder, _ := frontend[`networks`].(map[string]any)
	fopts, _ := fholder[`nc-net`].(map[string]any)
	if fopts[`ipv4_address`] != nil {
		t.Fatalf("frontend 不应带固定 IP: %+v", fopts)
	}
	if aliases, _ := fopts[`aliases`].([]any); len(aliases) != 1 || aliases[0] != `web` {
		t.Fatalf("frontend 别名未注入: %+v", fopts)
	}
	worker, _ := services[`worker`].(map[string]any)
	if !composeServiceHasNetwork(worker, `nc-net`) {
		t.Fatalf("attach_all 应接入未显式声明的服务: %+v", worker[`networks`])
	}
}

func TestStoreSpecMarshalNetworksMultiService(t *testing.T) {
	spec := &StoreAppSpec{
		Schema: `gopanel.store/v1`, Ident: `demo`, Name: `演示`, Version: `1.0.0`,
		Types: []string{`docker`},
		Networks: []StoreNetwork{
			{Name: `nc-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`, AttachAll: true,
				Service: `backend`, StaticIP: `10.202.0.10`, Aliases: []string{`api`}},
			{Name: `nc-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`,
				Service: `frontend`, Aliases: []string{`web`}},
		},
	}
	raw, err := spec.MarshalTOML()
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	text := string(raw)
	if strings.Count(text, `subnet = '10.202.0.0/24'`) != 1 {
		t.Fatalf("同名网络配置只应导出一份:\n%s", text)
	}
	back, err := ParseStoreApp(raw)
	if err != nil {
		t.Fatalf("回解析失败: %v\n%s", err, text)
	}
	if len(back.Networks) != 2 || !back.Networks[0].AttachAll {
		t.Fatalf("导出回解析网络不符: %+v", back.Networks)
	}
	if strings.Join(back.Networks[1].Aliases, `,`) != `web` || strings.Compare(back.Networks[1].StaticIP, ``) != 0 {
		t.Fatalf("第二条挂载回解析不符: %+v", back.Networks[1])
	}
}
