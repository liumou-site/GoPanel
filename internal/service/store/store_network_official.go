// store_network_official.go 官方商店应用的默认自定义网络。
//
// 「商店的应用默认要使用 gopanel 的自定义网络」这件事，落点不是安装时临时加一段，
// 而是**同步阶段写进官方商店的应用描述**：
//
//   - 面板是应用描述的产地之一（官方商店由面板预置、面板同步），补一份
//     [[networks]] 声明即可；用户点「预览编排」看到的就是最终进容器的编排；
//   - 描述里已声明网络的应用（应用作者更清楚该放哪个网段）原样保留；
//   - 用户从商店拉下来的描述存在本地库里，规范变了不会自己重写；标记 official
//     让面板认得出「这条是上一版面板补的」，升级时替换——手写声明永远不会被覆盖。
//
// 网段按引擎分开，统一落在 172 段：同一台宿主机可能同时运行 Docker / Kiri /
// Podman，三个引擎的默认网络各占一段才不会互相冲突；172.1-172.3 也避开了
// Docker 给自定义网络自动分配的 172.17-172.31，以及应用作者常用的 172.30。
// 网段在运行期按当前引擎解析（见 store_network_official_runtime.go），描述里
// 只写网络名，切引擎后不需要重写已同步的描述。实际创建时若宿主机已占用该
// 网段，运行期会回退到引擎自动分配，不阻断安装。
package service

import (
	"bytes"
	"fmt"
	"strings"

	settingsdata "cnb.cool/liumou178/GoPanel/internal/model/settings/container"

	"github.com/pelletier/go-toml/v2"
)

// 官方商店应用默认自定义网络的取值
const (
	OfficialStoreNetworkName = `gopanel-net`

	// 各引擎下的固定网段与网关：Docker 172.1、Kiri 172.2、Podman 172.3。
	officialStoreNetworkDockerSubnet  = `172.1.0.0/16`
	officialStoreNetworkDockerGateway = `172.1.0.1`
	officialStoreNetworkKiriSubnet    = `172.2.0.0/16`
	officialStoreNetworkKiriGateway   = `172.2.0.1`
	officialStoreNetworkPodmanSubnet  = `172.3.0.0/16`
	officialStoreNetworkPodmanGateway = `172.3.0.1`

	// officialStoreNetworkLegacySubnet 上一版面板补写过的 10.99 网段。
	officialStoreNetworkLegacySubnet = `10.99.0.0/16`
	// officialStoreNetworkOldestSubnet 更早一版面板补写过的 172.30 网段
	// （与应用作者常用的 172.30 冲突，已迁移）；同步旧描述时仍要认出并替换，
	// 避免同一条默认网络被追加两次。
	officialStoreNetworkOldestSubnet = `172.30.0.0/16`
)

// officialStoreNetworkRange 返回当前引擎下 gopanel-net 的固定网段与网关。
// 未指定引擎或无法识别（nerdctl 适配桥等）时按 Docker 处理，保证总有确定的
// 172 段可用。
func officialStoreNetworkRange(kind string) (subnet, gateway string) {
	kind = strings.TrimSpace(kind)
	switch {
	case strings.EqualFold(kind, settingsdata.KindKiri):
		return officialStoreNetworkKiriSubnet, officialStoreNetworkKiriGateway
	case strings.EqualFold(kind, settingsdata.KindPodman):
		return officialStoreNetworkPodmanSubnet, officialStoreNetworkPodmanGateway
	default:
		return officialStoreNetworkDockerSubnet, officialStoreNetworkDockerGateway
	}
}

// storeAuthorNetworks 返回应用作者自己声明的网络（过滤面板补写的 official
// 默认网络）。规范化结果按服务展开后同一网络可能有多条，调用方需要时自行去重。
func storeAuthorNetworks(nets []StoreNetwork) []StoreNetwork {
	out := make([]StoreNetwork, 0, len(nets))
	for _, n := range nets {
		if n.Official {
			continue
		}
		out = append(out, n)
	}
	return out
}

// applyStoreNetworkChoice 按安装向导的网络选择调整网络声明。
//
// 应用自己声明了 [[networks]] 时以应用注册的网络为准：安装向导不再展示
// 系统网络，这里也忽略请求里的网络选择，只保留作者声明（剥离面板补写的
// official 默认网络），避免同时接入应用网络与一个无关的系统网络。
//
// 应用没有作者网络时保持原有向导语义：
//   - ""（引擎默认网络）：剥离面板补写的 official 声明，容器落在 compose 项目默认网络；
//   - gopanel-net：保留 official 声明；
//   - 其它：追加一条接入全部服务的 external 声明。
func applyStoreNetworkChoice(nets []StoreNetwork, network string) []StoreNetwork {
	if authors := storeAuthorNetworks(nets); len(authors) > 0 {
		return authors
	}
	network = strings.TrimSpace(network)
	kept := make([]StoreNetwork, 0, len(nets)+1)
	for _, n := range nets {
		// 剥离面板补写的 gopanel-net：official 标记（新描述）或网络名
		// （存量旧描述未带 official 标记）都认
		if (n.Official || strings.Compare(n.Name, OfficialStoreNetworkName) == 0) && strings.Compare(network, OfficialStoreNetworkName) != 0 {
			continue
		}
		kept = append(kept, n)
	}
	if strings.Compare(network, ``) == 0 || strings.Compare(network, OfficialStoreNetworkName) == 0 {
		return kept
	}
	// 追加接入全部服务的声明；同名网络声明原样保留（注入层对同名 external 声明去重）
	return append(kept, StoreNetwork{Name: network, External: true, Official: true})
}

// isOfficialStoreNetworkSubnet 判断子网是否为面板给 gopanel-net 写过的取值
// （各引擎现值与两个历史网段）；其它子网视为用户自建，不删不改。
func isOfficialStoreNetworkSubnet(subnet string) bool {
	switch subnet {
	case officialStoreNetworkDockerSubnet, officialStoreNetworkKiriSubnet,
		officialStoreNetworkPodmanSubnet, officialStoreNetworkLegacySubnet,
		officialStoreNetworkOldestSubnet:
		return true
	}
	return false
}

// officialStoreNetworkNote 在应用描述里说明这条声明的来历（用户可见，
// 免得以后有人对着一段「凭空出现」的 [[networks]] 猜了半天）
const officialStoreNetworkNote = `# ── 面板补写的默认自定义网络（规范：商店应用默认使用 gopanel 自定义网络）──
# 网络名 gopanel-net，网段按引擎固定：Docker 172.1.0.0/16、Kiri 172.2.0.0/16、
# Podman 172.3.0.0/16；三段错开避免同一台机器上的引擎互相冲突，也不占用
# Docker 自动分配的 172.17-172.31 与应用作者常用的 172.30。
# 网段被宿主机占用时面板会改用引擎空闲地址池，安装不受影响。
# 应用作者在自己的描述里声明了 [[networks]] 时以作者的为准，面板不会覆盖。`

// applyOfficialStoreNetwork 为官方商店应用的 TOML 描述补写默认自定义网络。
// 规则：应用作者自己声明了任意 [[networks]] 时，完全使用作者的自定义网络，
// 不再追加 gopanel-net；只有一条网络声明都没有时才补默认网络。
// 幂等：已带 official 标记的声明会被替换（面板升级网段时只需改这里）；
// 作者后来补了自定义网络时，旧的 official 声明会被移除，避免两套网络并存。
// 返回的字节无法解析时按原文返回（同步流程随后会以同一份内容解析并给出告警，
// 不该在这里吞掉错误）。
func applyOfficialStoreNetwork(raw []byte, official bool) []byte {
	if !official {
		return raw
	}
	doc := map[string]any{}
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return raw
	}
	nets, _ := doc[`networks`].([]any)
	// 不写死网段：gopanel-net 的网段按当前引擎解析（Docker 172.1 / Kiri 172.2 /
	// Podman 172.3），描述里只声明网络名，切引擎后无需重写已同步的描述。
	net := map[string]any{
		`name`:     OfficialStoreNetworkName,
		`external`: true,
		`official`: true,
	}
	hasCustom := false
	kept := make([]any, 0, len(nets)+1)
	for _, item := range nets {
		entry, ok := item.(map[string]any)
		if !ok {
			// 非标准写法也视为作者自定义，保留且不注入默认网络
			hasCustom = true
			kept = append(kept, item)
			continue
		}
		if isOfficialNetworkEntry(entry) {
			continue // 旧官方声明先移除，是否重新追加由 hasCustom 决定
		}
		hasCustom = true
		kept = append(kept, item)
	}
	// 只有完全没有作者网络时才补 gopanel-net；作者自定义网络优先。
	if !hasCustom {
		kept = append(kept, net)
	}
	doc[`networks`] = kept
	rendered := renderOfficialStoreTOML(doc, officialStoreNetworkNote)
	if rendered == nil {
		return raw
	}
	return rendered
}

// isOfficialNetworkEntry 判断一条网络声明是否为面板早前补写的默认网络。
func isOfficialNetworkEntry(entry map[string]any) bool {
	if flag, ok := entry[`official`].(bool); ok && flag {
		return true
	}
	// 老描述（补写机制上线前）没有 official 标记，按名字 + 面板写过的子网认：
	// 只有这个组合才可能是面板自己写的，用户自建的 gopanel-net 不在此列。
	name, _ := entry[`name`].(string)
	if strings.Compare(strings.TrimSpace(name), OfficialStoreNetworkName) != 0 {
		return false
	}
	subnet, _ := entry[`subnet`].(string)
	return isOfficialStoreNetworkSubnet(strings.TrimSpace(subnet))
}

// renderOfficialStoreTOML 把描述文档编码回 TOML，并把说明注释插在 networks 段前。
// 编码失败（几乎不会发生）时返回 nil，由调用方原样返回旧描述。
func renderOfficialStoreTOML(doc map[string]any, note string) []byte {
	buf := &bytes.Buffer{}
	if err := toml.NewEncoder(buf).Encode(doc); err != nil {
		return nil
	}
	text := buf.String()
	if strings.Compare(note, ``) == 0 {
		return []byte(text)
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), `[[networks]]`) {
			continue
		}
		merged := append([]string{}, lines[:i]...)
		merged = append(merged, strings.Split(note, "\n")...)
		merged = append(merged, lines[i:]...)
		return []byte(strings.Join(merged, "\n"))
	}
	return []byte(text)
}

// officialStoreNetworkNoteOf 生成网络声明的可读说明（同步日志用）。
func officialStoreNetworkNoteOf() string {
	subnet, _ := officialStoreNetworkRange(storeOfficialNetworkKind())
	return fmt.Sprintf(`%s（%s，按当前引擎）`, OfficialStoreNetworkName, subnet)
}
