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
// 网段选 10.99.0.0/16：Docker 给默认 bridge / compose 网络优先分配
// 172.17-172.31 与 192.168 段，落在 10.99 可避开这些自动分配；同时不占用
// 应用作者常用的 172.30（NNIPMS 等应用会自行声明该网段）。实际创建时若
// 宿主机已占用该网段，运行期会回退到 Docker 自动分配（见
// store_network_official_runtime.go），不阻断安装。
package service

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// 官方商店应用默认自定义网络的取值
const (
	OfficialStoreNetworkName    = `gopanel-net`
	OfficialStoreNetworkSubnet  = `10.99.0.0/16`
	OfficialStoreNetworkGateway = `10.99.0.1`
	// officialStoreNetworkLegacySubnet 早期面板补写过的网段：与 172.30 应用
	// 自定义网络冲突，已迁移到 10.99；同步旧描述时仍要认出并替换，避免同一条
	// 默认网络被追加两次。
	officialStoreNetworkLegacySubnet = `172.30.0.0/16`
)

// officialStoreNetworkNote 在应用描述里说明这条声明的来历（用户可见，
// 免得以后有人对着一段「凭空出现」的 [[networks]] 猜了半天）
const officialStoreNetworkNote = `# ── 面板补写的默认自定义网络（规范：商店应用默认使用 gopanel 自定义网络）──
# 网络名 gopanel-net / 子网 10.99.0.0/16：` + "`docker network ls`" + ` 里可直接认出，
# 网段避开 Docker 默认分配池与应用作者常用的 172.30；网段被占用时面板会
# 自动改用 Docker 空闲地址池，安装不受影响。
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
	net := map[string]any{
		`name`:     OfficialStoreNetworkName,
		`subnet`:   OfficialStoreNetworkSubnet,
		`gateway`:  OfficialStoreNetworkGateway,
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
	// 老描述（补写机制上线前）没有 official 标记，按名字与子网认：
	// 这个组合只有面板自己会写，认错也不会伤到应用作者的声明
	name, _ := entry[`name`].(string)
	subnet, _ := entry[`subnet`].(string)
	name = strings.TrimSpace(name)
	subnet = strings.TrimSpace(subnet)
	return name == OfficialStoreNetworkName &&
		(subnet == OfficialStoreNetworkSubnet || subnet == officialStoreNetworkLegacySubnet)
}

// renderOfficialStoreTOML 把描述文档编码回 TOML，并把说明注释插在 networks 段前。
// 编码失败（几乎不会发生）时返回 nil，由调用方原样返回旧描述。
func renderOfficialStoreTOML(doc map[string]any, note string) []byte {
	buf := &bytes.Buffer{}
	if err := toml.NewEncoder(buf).Encode(doc); err != nil {
		return nil
	}
	text := buf.String()
	if note == `` {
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
	return fmt.Sprintf(`%s（%s）`, OfficialStoreNetworkName, OfficialStoreNetworkSubnet)
}
