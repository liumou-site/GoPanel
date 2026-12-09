// store_network_official_test.go 官方商店默认自定义网络：描述补写与规范化。
package service

import (
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// TestApplyOfficialStoreNetwork 补写默认自定义网络：幂等、保留作者声明、非官方不动。
func TestApplyOfficialStoreNetwork(t *testing.T) {
	base := "schema = \"gopanel.store/v1\"\nident = \"demo\"\nname = \"Demo\"\ncompose = \"\"\"\nservices:\n  demo:\n    image: ${CHANNEL_IMAGE}\n\"\"\"\n"

	t.Run(`首次补写并能在规范化阶段解析出网络`, func(t *testing.T) {
		patched := applyOfficialStoreNetwork([]byte(base), true)
		if !strings.Contains(string(patched), `[[networks]]`) {
			t.Fatalf("应补上 [[networks]] 声明:\n%s", patched)
		}
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("补写后的描述应可解析: %v", err)
		}
		if len(spec.Networks) != 1 {
			t.Fatalf("应解析出 1 条网络声明: %+v", spec.Networks)
		}
		net := spec.Networks[0]
		if strings.Compare(net.Name, OfficialStoreNetworkName) != 0 || strings.Compare(net.Subnet, ``) != 0 {
			t.Fatalf("网络取值不符（网段由运行期按引擎解析，描述里不写死）: %+v", net)
		}
		if !net.Official {
			t.Fatalf("补写的声明应带 official 标记: %+v", net)
		}
		if !net.External {
			t.Fatalf("官方默认网络应由面板统一创建，声明为 external: %+v", net)
		}
	})

	t.Run(`重复补写幂等`, func(t *testing.T) {
		once := applyOfficialStoreNetwork([]byte(base), true)
		twice := applyOfficialStoreNetwork(once, true)
		if strings.Compare(string(once), string(twice)) != 0 {
			t.Fatalf("第二次补写不应改动内容:\n%s\n---\n%s", once, twice)
		}
		spec, err := ParseStoreApp(twice)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 {
			t.Fatalf("不应重复追加网络声明: %+v", spec.Networks)
		}
	})

	t.Run(`应用作者声明的网络优先且不再追加默认网络`, func(t *testing.T) {
		author := base + "\n[[networks]]\nname = \"app-net\"\nsubnet = \"10.201.0.0/24\"\n"
		patched := applyOfficialStoreNetwork([]byte(author), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		names := make([]string, 0, len(spec.Networks))
		for _, n := range spec.Networks {
			names = append(names, n.Name)
		}
		got := strings.Join(names, `,`)
		if strings.Compare(got, `app-net`) != 0 {
			t.Fatalf("有自定义网络时不应追加 gopanel-net: %s", got)
		}
		if spec.Networks[0].Official {
			t.Fatalf("作者声明不应被打上 official 标记: %+v", spec.Networks[0])
		}
	})

	t.Run(`作者补了自定义网络时移除旧默认网络`, func(t *testing.T) {
		mixed := base + "\n[[networks]]\nname = \"app-net\"\nsubnet = \"10.201.0.0/24\"\n" +
			"\n[[networks]]\nname = \"gopanel-net\"\nsubnet = \"" + officialStoreNetworkDockerSubnet + "\"\nofficial = true\n"
		patched := applyOfficialStoreNetwork([]byte(mixed), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 || strings.Compare(spec.Networks[0].Name, `app-net`) != 0 {
			t.Fatalf("应只保留作者网络并移除旧 gopanel-net: %+v", spec.Networks)
		}
	})

	t.Run(`升级网段时替换旧的官方声明`, func(t *testing.T) {
		old := base + "\n[[networks]]\nname = \"gopanel-net\"\nsubnet = \"172.28.0.0/16\"\nofficial = true\n"
		patched := applyOfficialStoreNetwork([]byte(old), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 || strings.Compare(spec.Networks[0].Subnet, ``) != 0 {
			t.Fatalf("旧官方声明应被替换为不带固定网段的当前声明: %+v", spec.Networks)
		}
	})

	t.Run(`按名字与子网认出早期无标记的声明`, func(t *testing.T) {
		old := base + "\n[[networks]]\nname = \"gopanel-net\"\nsubnet = \"" + officialStoreNetworkLegacySubnet + "\"\n"
		patched := applyOfficialStoreNetwork([]byte(old), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 {
			t.Fatalf("早期官方声明应被识别并去重: %+v", spec.Networks)
		}
	})

	t.Run(`认出旧网段的早期声明并替换`, func(t *testing.T) {
		old := base + "\n[[networks]]\nname = \"gopanel-net\"\nsubnet = \"" + officialStoreNetworkOldestSubnet + "\"\n"
		patched := applyOfficialStoreNetwork([]byte(old), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 || strings.Compare(spec.Networks[0].Subnet, ``) != 0 {
			t.Fatalf("旧网段声明应被替换: %+v", spec.Networks)
		}
	})

	t.Run(`用户自建的同名网络不被当成官方声明`, func(t *testing.T) {
		// 没有 official 标记、子网也不是面板写过的取值：作者自己的 gopanel-net，
		// 补写时不能被删掉或改写。
		custom := base + "\n[[networks]]\nname = \"gopanel-net\"\nsubnet = \"10.201.0.0/24\"\n"
		patched := applyOfficialStoreNetwork([]byte(custom), true)
		spec, err := ParseStoreApp(patched)
		if err != nil {
			t.Fatalf("解析失败: %v", err)
		}
		if len(spec.Networks) != 1 || strings.Compare(spec.Networks[0].Subnet, `10.201.0.0/24`) != 0 ||
			spec.Networks[0].Official {
			t.Fatalf("作者自建网络应原样保留: %+v", spec.Networks)
		}
	})

	t.Run(`非官方仓库原样返回`, func(t *testing.T) {
		if got := string(applyOfficialStoreNetwork([]byte(base), false)); strings.Compare(got, base) != 0 {
			t.Fatalf("非官方仓库不应改写描述:\n%s", got)
		}
	})

	t.Run(`无法解析的描述原样返回`, func(t *testing.T) {
		broken := []byte("schema = [\n")
		if got := string(applyOfficialStoreNetwork(broken, true)); strings.Compare(got, string(broken)) != 0 {
			t.Fatalf("解析失败应原样返回，交由同步流程告警")
		}
	})

	t.Run(`补写结果仍是合法 TOML`, func(t *testing.T) {
		patched := applyOfficialStoreNetwork([]byte(base), true)
		var doc map[string]any
		if err := toml.Unmarshal(patched, &doc); err != nil {
			t.Fatalf("输出不是合法 TOML: %v", err)
		}
		if doc[`compose`] == nil {
			t.Fatalf("原有字段丢失:\n%s", patched)
		}
	})
}

// TestOfficialStoreNetworkRange 按引擎分配网段：Docker 172.1、Kiri 172.2、
// Podman 172.3，未知引擎回落到 Docker 段。
func TestOfficialStoreNetworkRange(t *testing.T) {
	cases := []struct {
		name    string
		kind    string
		subnet  string
		gateway string
	}{
		{name: `docker`, kind: `docker`, subnet: `172.1.0.0/16`, gateway: `172.1.0.1`},
		{name: `kiri`, kind: `kiri`, subnet: `172.2.0.0/16`, gateway: `172.2.0.1`},
		{name: `podman`, kind: `podman`, subnet: `172.3.0.0/16`, gateway: `172.3.0.1`},
		{name: `大小写与空白`, kind: ` Kiri `, subnet: `172.2.0.0/16`, gateway: `172.2.0.1`},
		{name: `未知引擎按 docker`, kind: `nerdctl`, subnet: `172.1.0.0/16`, gateway: `172.1.0.1`},
		{name: `空引擎按 docker`, kind: ``, subnet: `172.1.0.0/16`, gateway: `172.1.0.1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subnet, gateway := officialStoreNetworkRange(tc.kind)
			if strings.Compare(subnet, tc.subnet) != 0 || strings.Compare(gateway, tc.gateway) != 0 {
				t.Fatalf("引擎 %q 应为 %s / %s，实际 %s / %s",
					tc.kind, tc.subnet, tc.gateway, subnet, gateway)
			}
		})
	}
}

// TestIsOfficialStoreNetworkSubnet 只有面板写过的子网参与迁移，其它视为用户自建。
func TestIsOfficialStoreNetworkSubnet(t *testing.T) {
	for _, subnet := range []string{
		`172.1.0.0/16`, `172.2.0.0/16`, `172.3.0.0/16`,
		`10.99.0.0/16`, `172.30.0.0/16`,
	} {
		if !isOfficialStoreNetworkSubnet(subnet) {
			t.Fatalf("%s 应为面板写过的网段", subnet)
		}
	}
	for _, subnet := range []string{``, `172.17.0.0/16`, `10.201.0.0/24`} {
		if isOfficialStoreNetworkSubnet(subnet) {
			t.Fatalf("%s 不应被当成面板网段", subnet)
		}
	}
}
