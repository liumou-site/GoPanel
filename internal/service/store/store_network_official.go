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
// 网段选 172.30.0.0/16：Docker 默认给 compose 网络分配 172.17-172.31，撞上就是
// 整个编排起不来；10.x 又常被企业内网占用，所以落到默认池之外。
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
	OfficialStoreNetworkSubnet  = `172.30.0.0/16`
	OfficialStoreNetworkGateway = `172.30.0.1`
)

// officialStoreNetworkNote 在应用描述里说明这条声明的来历（用户可见，
// 免得以后有人对着一段「凭空出现」的 [[networks]] 猜了半天）
const officialStoreNetworkNote = `# ── 面板补写的默认自定义网络（规范：商店应用默认使用 gopanel 自定义网络）──
# 网络名 gopanel-net / 子网 172.30.0.0/16：` + "`docker network ls`" + ` 里可直接认出，
# 网段在 Docker 默认分配池之外，避免与其它编排抢地址。
# 应用作者在自己的描述里声明了 [[networks]] 时以作者的为准，面板不会覆盖。`

// applyOfficialStoreNetwork 为官方商店应用的 TOML 描述补写默认自定义网络。
// 幂等：已带 official 标记的声明会被替换（面板升级网段时只需改这里），
// 应用自己声明的网络一条不动。返回的字节无法解析时按原文返回（同步流程
// 随后会以同一份内容解析并给出告警，不该在这里吞掉错误）。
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
		`official`: true,
	}
	kept := make([]any, 0, len(nets)+1)
	replaced := false
	for _, item := range nets {
		entry, ok := item.(map[string]any)
		if !ok {
			kept = append(kept, item)
			continue
		}
		if isOfficialNetworkEntry(entry) {
			if !replaced {
				kept = append(kept, net)
				replaced = true
			}
			continue
		}
		kept = append(kept, item)
	}
	if !replaced {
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
	return strings.TrimSpace(name) == OfficialStoreNetworkName &&
		strings.TrimSpace(subnet) == OfficialStoreNetworkSubnet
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
