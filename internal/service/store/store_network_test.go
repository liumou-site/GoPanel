// store_network_test.go 自定义网络声明的解析校验与编排注入单测（不触 Docker）。
package service

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestNormalizeStoreNetworks 规范化与校验：合法声明保留，非法声明报错 / 丢弃。
func TestNormalizeStoreNetworks(t *testing.T) {
	t.Run(`合法声明与缺省驱动`, func(t *testing.T) {
		nets, err := normalizeStoreNetworks([]networkRaw{
			{Name: `app-net`, Subnet: `172.20.0.0/16`, Service: `backend`, StaticIP: `172.20.0.9`},
		})
		if err != nil {
			t.Fatalf("合法声明应通过: %v", err)
		}
		if len(nets) != 1 || strings.Compare(nets[0].Driver, `bridge`) != 0 {
			t.Fatalf("驱动缺省应为 bridge: %+v", nets)
		}
	})
	t.Run(`非法网络名被丢弃`, func(t *testing.T) {
		nets, err := normalizeStoreNetworks([]networkRaw{
			{Name: `bad name`}, {Name: `ok-net`},
		})
		if err != nil {
			t.Fatalf("不应报错: %v", err)
		}
		if len(nets) != 1 || strings.Compare(nets[0].Name, `ok-net`) != 0 {
			t.Fatalf("非法名应被丢弃: %+v", nets)
		}
	})
	t.Run(`重名去重`, func(t *testing.T) {
		nets, err := normalizeStoreNetworks([]networkRaw{{Name: `dup`}, {Name: `dup`}})
		if err != nil {
			t.Fatalf("不应报错: %v", err)
		}
		if len(nets) != 1 {
			t.Fatalf("重名应去重: %+v", nets)
		}
	})
	t.Run(`固定 IP 不在子网内报错`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{
			Name: `app-net`, Subnet: `172.20.0.0/16`, Service: `backend`, StaticIP: `10.0.0.9`,
		}})
		if err == nil {
			t.Fatalf("越界固定 IP 应报错")
		}
	})
	t.Run(`有固定 IP 缺服务名报错`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{
			Name: `app-net`, Subnet: `172.20.0.0/16`, StaticIP: `172.20.0.9`,
		}})
		if err == nil {
			t.Fatalf("缺 service 应报错")
		}
	})
	t.Run(`有固定 IP 缺子网报错`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{
			Name: `app-net`, Service: `backend`, StaticIP: `172.20.0.9`,
		}})
		if err == nil {
			t.Fatalf("缺 subnet 应报错")
		}
	})
	t.Run(`网关不在子网内报错`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{
			Name: `app-net`, Subnet: `172.20.0.0/16`, Gateway: `192.168.1.1`,
		}})
		if err == nil {
			t.Fatalf("越界网关应报错")
		}
	})
	t.Run(`非法子网报错`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{Name: `app-net`, Subnet: `not-a-cidr`}})
		if err == nil {
			t.Fatalf("非法子网应报错")
		}
	})
	t.Run(`IPv6 子网不支持`, func(t *testing.T) {
		_, err := normalizeStoreNetworks([]networkRaw{{Name: `app-net`, Subnet: `fd00::/64`}})
		if err == nil {
			t.Fatalf("IPv6 子网应报错")
		}
	})
}

// TestInjectStoreNetworks 注入：顶层声明 + 服务接入 + 固定 IP 落地。
func TestInjectStoreNetworks(t *testing.T) {
	t.Run(`新建声明并接入固定 IP`, func(t *testing.T) {
		compose := "services:\n  backend:\n    image: app:1\n"
		out, warnings, err := injectStoreNetworks(compose, []StoreNetwork{{
			Name: `app-net`, Driver: `bridge`, Subnet: `172.20.0.0/16`,
			Gateway: `172.20.0.1`, Service: `backend`, StaticIP: `172.20.0.9`,
		}})
		if err != nil {
			t.Fatalf("注入失败: %v", err)
		}
		if len(warnings) != 0 {
			t.Fatalf("不应有告警: %v", warnings)
		}
		doc := unmarshalCompose(t, out)
		nets, _ := doc[`networks`].(map[string]any)
		decl, _ := nets[`app-net`].(map[string]any)
		ipam, _ := decl[`ipam`].(map[string]any)
		cfgs, _ := ipam[`config`].([]any)
		if len(cfgs) != 1 {
			t.Fatalf("ipam.config 缺失: %+v", decl)
		}
		cfg, _ := cfgs[0].(map[string]any)
		if cfg[`subnet`] != `172.20.0.0/16` || cfg[`gateway`] != `172.20.0.1` {
			t.Fatalf("ipam.config 内容不符: %+v", cfg)
		}
		// 服务接入长语法映射（compose 不接受列表里套映射）
		services, _ := doc[`services`].(map[string]any)
		svc, _ := services[`backend`].(map[string]any)
		holder, _ := svc[`networks`].(map[string]any)
		opts, _ := holder[`app-net`].(map[string]any)
		if opts[`ipv4_address`] != `172.20.0.9` {
			t.Fatalf("固定 IP 未注入: %+v", holder)
		}
	})

	t.Run(`external 网络只声明 external`, func(t *testing.T) {
		compose := "services:\n  web:\n    image: nginx\n"
		out, _, err := injectStoreNetworks(compose, []StoreNetwork{{
			Name: `ext-net`, External: true, Subnet: `172.21.0.0/16`,
		}})
		if err != nil {
			t.Fatalf("注入失败: %v", err)
		}
		doc := unmarshalCompose(t, out)
		nets, _ := doc[`networks`].(map[string]any)
		decl, _ := nets[`ext-net`].(map[string]any)
		if decl[`external`] != true || decl[`name`] != `ext-net` {
			t.Fatalf("external 声明不符: %+v", decl)
		}
		if _, has := decl[`ipam`]; has {
			t.Fatalf("external 网络不应写 ipam: %+v", decl)
		}
	})

	t.Run(`模板已声明的同名网络跳过并告警`, func(t *testing.T) {
		compose := "services:\n  web:\n    image: nginx\nnetworks:\n  app-net:\n    driver: overlay\n"
		out, warnings, err := injectStoreNetworks(compose, []StoreNetwork{{Name: `app-net`, Subnet: `172.20.0.0/16`}})
		if err != nil {
			t.Fatalf("注入失败: %v", err)
		}
		if len(warnings) == 0 || !strings.Contains(warnings[0], `模板优先`) {
			t.Fatalf("应告警模板优先: %v", warnings)
		}
		doc := unmarshalCompose(t, out)
		nets, _ := doc[`networks`].(map[string]any)
		decl, _ := nets[`app-net`].(map[string]any)
		if decl[`driver`] != `overlay` {
			t.Fatalf("模板声明不应被覆盖: %+v", decl)
		}
	})

	t.Run(`服务不存在告警`, func(t *testing.T) {
		compose := "services:\n  web:\n    image: nginx\n"
		_, warnings, err := injectStoreNetworks(compose, []StoreNetwork{{
			Name: `app-net`, Subnet: `172.20.0.0/16`, Service: `missing`, StaticIP: `172.20.0.9`,
		}})
		if err != nil {
			t.Fatalf("注入失败: %v", err)
		}
		if len(warnings) == 0 || !strings.Contains(warnings[0], `不存在服务 missing`) {
			t.Fatalf("应告警服务不存在: %v", warnings)
		}
	})

	t.Run(`已有长语法网络补充地址`, func(t *testing.T) {
		compose := "services:\n  backend:\n    image: app:1\n    networks:\n      app-net:\n        aliases:\n          - api\n"
		out, _, err := injectStoreNetworks(compose, []StoreNetwork{{
			Name: `app-net`, Service: `backend`, StaticIP: `172.20.0.9`, Subnet: `172.20.0.0/16`,
		}})
		if err != nil {
			t.Fatalf("注入失败: %v", err)
		}
		doc := unmarshalCompose(t, out)
		services, _ := doc[`services`].(map[string]any)
		svc, _ := services[`backend`].(map[string]any)
		nm, _ := svc[`networks`].(map[string]any)
		opts, _ := nm[`app-net`].(map[string]any)
		if opts[`ipv4_address`] != `172.20.0.9` {
			t.Fatalf("固定 IP 未补进原有配置: %+v", nm)
		}
		if aliases, _ := opts[`aliases`].([]any); len(aliases) != 1 {
			t.Fatalf("原有别名丢失: %+v", opts)
		}
	})

	t.Run(`空声明原样返回`, func(t *testing.T) {
		compose := "services:\n  web:\n    image: nginx\n"
		out, warnings, err := injectStoreNetworks(compose, nil)
		if err != nil || strings.Compare(out, compose) != 0 || warnings != nil {
			t.Fatalf("空声明应原样返回: %q %v %v", out, warnings, err)
		}
	})

	t.Run(`YAML 非法返回错误`, func(t *testing.T) {
		_, _, err := injectStoreNetworks("services: [\n", []StoreNetwork{{Name: `app-net`}})
		if err == nil {
			t.Fatalf("非法 YAML 应返回错误")
		}
	})

	// 回归：空编排（binary 应用没有 compose / docker 应用缺模板）+ 声明了
	// networks 时，此前在 nil map 上赋值 panic 拖垮面板进程（store_network_inject.go）
	t.Run(`空编排返回错误不 panic`, func(t *testing.T) {
		_, _, err := injectStoreNetworks(``, []StoreNetwork{{Name: `gopanel-net`, Subnet: `172.30.0.0/16`}})
		if err == nil || !strings.Contains(err.Error(), `编排文件为空`) {
			t.Fatalf("空编排应返回错误: %v", err)
		}
		_, _, err = injectStoreNetworks("   \n  ", []StoreNetwork{{Name: `gopanel-net`}})
		if err == nil {
			t.Fatalf("纯空白编排应返回错误: %v", err)
		}
	})
}

// TestInjectStoreNetworksOfficialAllServices 官方默认网络必须接入全部服务，
// 否则 compose 仍会为项目创建 <项目>_default 网络（DOCKER-FORWARD 报错现场）。
func TestInjectStoreNetworksOfficialAllServices(t *testing.T) {
	compose := `services:
  web:
    image: nginx
    networks:
      - app-net
  api:
    image: app:1
  agent:
    image: app:1
    network_mode: host
`
	nets := renderStoreNetworks([]StoreNetwork{{
		Name: OfficialStoreNetworkName, Official: true,
	}}, nil)
	out, warnings, err := injectStoreNetworks(compose, nets)
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	doc := unmarshalCompose(t, out)
	declared, _ := doc[`networks`].(map[string]any)
	decl, _ := declared[OfficialStoreNetworkName].(map[string]any)
	if decl[`external`] != true {
		t.Fatalf("官方网络应声明为 external，避免被单个项目拥有: %+v", decl)
	}
	services, _ := doc[`services`].(map[string]any)
	for _, name := range []string{`web`, `api`} {
		svc, _ := services[name].(map[string]any)
		if !composeServiceHasNetwork(svc, OfficialStoreNetworkName) {
			t.Fatalf("服务 %s 未接入 %s: %+v", name, OfficialStoreNetworkName, svc[`networks`])
		}
	}
	web, _ := services[`web`].(map[string]any)
	if !composeServiceHasNetwork(web, `app-net`) {
		t.Fatalf("作者声明的 app-net 不应丢失: %+v", web[`networks`])
	}
	agent, _ := services[`agent`].(map[string]any)
	if agent[`networks`] != nil {
		t.Fatalf("host 网络服务不应被接入 networks: %+v", agent[`networks`])
	}
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, "\n"), `network_mode=host`) {
		t.Fatalf("应告警 host 服务被跳过: %v", warnings)
	}
}

// composeServiceHasNetwork 判断服务的 networks 字段是否包含指定网络
// （兼容短语法字符串列表、长语法列表与映射三种写法）。
func composeServiceHasNetwork(svc map[string]any, name string) bool {
	switch v := svc[`networks`].(type) {
	case []any:
		for _, item := range v {
			switch entry := item.(type) {
			case string:
				if strings.Compare(entry, name) == 0 {
					return true
				}
			case map[string]any:
				if _, ok := entry[name]; ok {
					return true
				}
			}
		}
	case map[string]any:
		_, ok := v[name]
		return ok
	}
	return false
}

// TestStoreNetworkServiceNamesAndSummary 辅助函数：服务名去重排序与摘要文本。
func TestStoreNetworkServiceNamesAndSummary(t *testing.T) {
	nets := []StoreNetwork{
		{Name: `b-net`, Subnet: `172.22.0.0/16`, Service: `web`, StaticIP: `172.22.0.5`},
		{Name: `a-net`, Service: `web`},
		{Name: `c-net`, Service: `db`, StaticIP: `172.23.0.5`},
	}
	names := storeNetworkServiceNames(nets)
	if strings.Compare(strings.Join(names, `,`), `db,web`) != 0 {
		t.Fatalf("服务名应去重并排序: %v", names)
	}
	summary := storeNetworkSummary(nets)
	if !strings.Contains(summary, `b-net(172.22.0.0/16) → web=172.22.0.5`) {
		t.Fatalf("摘要不符: %s", summary)
	}
}

// unmarshalCompose 把注入结果解析回 map，便于字段级断言。
func unmarshalCompose(t *testing.T, compose string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(compose), &doc); err != nil {
		t.Fatalf("注入结果不是合法 YAML: %v\n%s", err, compose)
	}
	return doc
}

// TestInjectStoreNetworksShortSyntaxUpgrade 短语法网络列表在注入固定 IP 时
// 整体升级为长语法（compose 不允许同一服务混用两种写法）。
func TestInjectStoreNetworksShortSyntaxUpgrade(t *testing.T) {
	compose := "services:\n  backend:\n    image: app:1\n    networks:\n      - app-net\n      - other-net\n"
	out, _, err := injectStoreNetworks(compose, []StoreNetwork{{
		Name: `app-net`, Service: `backend`, StaticIP: `172.20.0.9`, Subnet: `172.20.0.0/16`,
	}})
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	doc := unmarshalCompose(t, out)
	services, _ := doc[`services`].(map[string]any)
	svc, _ := services[`backend`].(map[string]any)
	holder, _ := svc[`networks`].(map[string]any)
	if len(holder) != 2 {
		t.Fatalf("原有网络条目应保留: %+v", svc[`networks`])
	}
	opts, _ := holder[`app-net`].(map[string]any)
	if opts[`ipv4_address`] != `172.20.0.9` {
		t.Fatalf("固定 IP 未注入: %+v", holder)
	}
	if _, hit := holder[`other-net`]; !hit {
		t.Fatalf("网络条目升级后应保留全部: %+v", holder)
	}
}
