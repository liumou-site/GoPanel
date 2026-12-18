// store_network_app_runtime_test.go 应用注册网络的配置比对、去重与安装前校验纯逻辑。
package service

import (
	"strings"
	"testing"
)

func TestStoreNetworkConfigMismatch(t *testing.T) {
	makeInfo := func(driver, subnet, gateway string) storeNetworkInspect {
		info := storeNetworkInspect{Name: `app-net`, Driver: driver}
		if subnet != `` || gateway != `` {
			info.IPAM.Config = append(info.IPAM.Config, struct {
				Subnet  string `json:"Subnet"`
				Gateway string `json:"Gateway"`
			}{Subnet: subnet, Gateway: gateway})
		}
		return info
	}
	cases := []struct {
		name  string
		info  storeNetworkInspect
		want  storeNetworkExpect
		match bool
		part  string
	}{
		{
			name: `网段与显式网关一致`,
			info: makeInfo(`bridge`, `10.202.0.0/24`, `10.202.0.1`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`, Gateway: `10.202.0.1`},
		},
		{
			name: `网关缺省按子网首个可用地址比较`,
			info: makeInfo(`bridge`, `10.202.0.0/24`, `10.202.0.1`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`},
		},
		{
			name: `网段不一致`,
			info: makeInfo(`bridge`, `10.203.0.0/24`, `10.203.0.1`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`},
			part: `网段不一致`,
		},
		{
			name: `网关不一致`,
			info: makeInfo(`bridge`, `10.202.0.0/24`, `10.202.0.254`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`, Gateway: `10.202.0.1`},
			part: `网关不一致`,
		},
		{
			name: `缺省网关与现有自定义网关不一致`,
			info: makeInfo(`bridge`, `10.202.0.0/24`, `10.202.0.254`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`},
			part: `网关不一致`,
		},
		{
			name: `驱动不一致`,
			info: makeInfo(`overlay`, `10.202.0.0/24`, `10.202.0.1`),
			want: storeNetworkExpect{Name: `app-net`, Driver: `bridge`, Subnet: `10.202.0.0/24`},
			part: `驱动不一致`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := storeNetworkConfigMismatch(tc.info, tc.want)
			if tc.match && got != `` {
				t.Fatalf("应判定一致，实际: %s", got)
			}
			if !tc.match && !strings.Contains(got, tc.part) {
				t.Fatalf("应返回包含 %q 的不一致原因，实际 %q", tc.part, got)
			}
		})
	}
}

func TestUniqueStoreAppNetworkExpectsAndContainers(t *testing.T) {
	nets := []StoreNetwork{
		{Name: `z-net`, Driver: `bridge`, Subnet: `10.0.1.0/24`, Service: `web`},
		{Name: `a-net`, Subnet: `10.0.0.0/24`, Service: `api`, AttachAll: true},
		{Name: `z-net`, Subnet: `10.0.1.0/24`, Service: `worker`},
	}
	got := uniqueStoreAppNetworkExpects(nets)
	if len(got) != 2 || strings.Compare(got[0].Name, `a-net`) != 0 || got[0].Driver != `bridge` {
		t.Fatalf("应按名称排序去重并补默认驱动: %+v", got)
	}
	if strings.Compare(got[1].Name, `z-net`) != 0 {
		t.Fatalf("去重后第二条应为 z-net: %+v", got)
	}
	info := storeNetworkInspect{Containers: map[string]struct {
		Name string `json:"Name"`
	}{
		`1111111111111111`: {Name: `/web`},
		`2222222222222222`: {Name: ``},
	}}
	names := storeNetworkContainerNames(info)
	if len(names) != 2 || strings.Compare(names[0], `222222222222`) != 0 || strings.Compare(names[1], `web`) != 0 {
		t.Fatalf("容器引用名应排序并去除前导 /: %+v", names)
	}
}

func TestStoreAuthorNetworksFiltersOfficial(t *testing.T) {
	nets := []StoreNetwork{
		{Name: `gopanel-net`, External: true, Official: true},
		{Name: `app-net`, Subnet: `10.202.0.0/24`, Service: `backend`, Aliases: []string{`api`}},
		{Name: `app-net`, Subnet: `10.202.0.0/24`, Service: `frontend`},
	}
	got := storeAuthorNetworks(nets)
	if len(got) != 2 {
		t.Fatalf("应仅过滤 official 网络，保留作者声明（含按服务展开的多条）: %+v", got)
	}
	for _, n := range got {
		if strings.Compare(n.Name, `app-net`) != 0 || n.Official {
			t.Fatalf("作者网络不符: %+v", n)
		}
	}
}
