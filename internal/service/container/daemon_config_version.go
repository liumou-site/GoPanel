// daemon_config_version.go daemon.json 配置项的版本矩阵与校验。
//
// 与 daemon_config_validate.go 分工：
//   - 那边判断「这个**值**会不会把 Docker 写死」（地址池写错、ulimit 写错）；
//   - 这边判断「这个**项**在当前版本存不存在」（26 上写 29 的选项、29 上写
//     26 已移除的选项）。
//
// 两者都必须在**写盘前**拦下：daemon.json 里多一个当前版本不认识的字段，
// dockerd 会以「unknown field」拒绝启动 —— 得到的不是「配置不生效」，
// 而是全机容器停摆。版本信息因此是校验的必要输入，不能靠猜。
//
// 版本事实来源：Docker Engine 官方 release notes 与 dockerd 参考手册
// （见每项 Note 里标的版本）。只收录**面板可编辑**的字段，不做通用校验器 ——
// 一个字段的版本边界得有出处，宁缺毋滥。
package container

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/moby/moby/client"
)

// OptionVersion daemon.json 单个配置项的版本边界。
//
// Deprecated 与 Removed 分开记：Docker 对不再支持的字段有两种处置 ——
// 「留着但不再生效并打告警」与「直接删掉」。面板要给的是不同的话，
// 所以不能合并成一个「不支持」布尔值。
type OptionVersion struct {
	// Key daemon.json 字段名
	Key string
	// Label 中文名（界面直接呈现）
	Label string
	// MinMajor / MinMinor 引入并开始生效的版本（0,0 表示 26 之前即有，不标注）
	MinMajor, MinMinor int
	// DeprecatedMajor / DeprecatedMinor 起标记为废弃的版本（0,0 表示未废弃）
	DeprecatedMajor, DeprecatedMinor int
	// RemovedMajor / RemovedMinor 起被移除的版本（0,0 表示未移除）
	RemovedMajor, RemovedMinor int
	// Note 一句话说明（为什么有这个版本边界）
	Note string
}

// optionVersions 面板可编辑字段的版本矩阵（按字段名索引）。
//
// 入表标准：**有版本边界，或版本语义会随版本变化**。因此表里有两类条目：
//   - 有 Min / Deprecated / Removed 的：参与校验（能不能写）与适用性判断；
//   - 只有 Note 的（如 ip6tables）：一直可用，但版本行为不同，说明值得带给用户。
//
// cgroup-driver、storage-driver、log-opts 这些从 1.x 就存在、行为也稳定的项
// 不在此表内 —— 给它们编一个引入版本是没有出处的猜测，只会制造假结论。
var optionVersions = []OptionVersion{
	{
		Key: `ip6tables`, Label: `ip6tables`,
		Note: `26 及更早版本 ip6tables 属试验特性，启用需同时打开 experimental；27 起脱离试验并默认开启，无需再配 experimental`,
	},
	{
		Key: `experimental`, Label: `试验特性`,
		DeprecatedMajor: 27, DeprecatedMinor: 0,
		Note: `27 起 IPv6 / ip6tables 不再需要 experimental，仅为兼容旧配置保留；无其他试验特性依赖时建议关闭`,
	},
	{
		Key: `firewall-backend`, Label: `防火墙后端`,
		MinMajor: 28, MinMinor: 1,
		Note: `28.1 起支持 firewall-backend（nftables 起为试验特性），26 / 27 上不可配置`,
	},
	{
		Key: `features`, Label: `特性开关（features）`,
		MinMajor: 28, MinMinor: 0,
		Note: `28 起以 features 对象取代散落的实验开关（如 cdi）`,
	},
	{
		Key: `default-network-opts`, Label: `网络默认选项`,
		MinMajor: 27, MinMinor: 0,
		Note: `27 起支持 default-network-opts（可在 daemon 层为新建 bridge 网络默认开启 IPv6）`,
	},
}

// optionVersionOf 查字段的版本边界（无边界时返回 false）
func optionVersionOf(key string) (OptionVersion, bool) {
	for _, ov := range optionVersions {
		if strings.EqualFold(ov.Key, key) {
			return ov, true
		}
	}
	return OptionVersion{}, false
}

// versionIssue 单项版本冲突：分「阻断」与「提醒」两类。
//
// 为什么必须分开：两种现场对 Docker 的后果完全不同 ——
//   - 用了当前版本不认识的字段（太新）或用已被移除的字段（已删）：
//     dockerd 直接拒绝启动，**必须拦**；
//   - 用了已废弃但尚在生效的字段（如 27 之后的 experimental）：
//     Docker 照常启动，只是刷一条告警日志，**不该拦**，提醒即可。
//
// 合成一个 error 会让「写 experimental 就被拒」这种过度拦截发生。
type versionIssue struct {
	// Blocking true 表示必须拦下（会导致守护进程起不来）
	Blocking bool
	// Message 用户可见文案（含字段名、版本边界与后果）
	Message string
}

// validateOptionVersions 写盘前的版本校验：只返回**阻断级**冲突的第一条。
//
// 提醒级（已废弃）不在这里返回，它由界面展示：写盘是该放行的 —— 把警告
// 做成错误会让「在 29 上保留 experimental 的旧配置」无法保存，而 Docker
// 本身是接受的。
//
// known=false（版本读不到）时直接放行：没有版本就没有判断依据，
// 不在这里制造假结论。
func validateOptionVersions(merged map[string]any, v DockerVersion, known bool) error {
	for _, issue := range collectVersionIssues(merged, v, known) {
		if issue.Blocking {
			return fmt.Errorf(`%s`, issue.Message)
		}
	}
	return nil
}

// collectVersionIssues 收集全部版本冲突（阻断级在前，提醒级在后）。
//
// 写盘前只管「拦不拦」，precheck 需要「说清楚每一项」，两处共用这一份判断，
// 避免「校验通过但预检报错」这种自相矛盾的口径分裂。
func collectVersionIssues(merged map[string]any, v DockerVersion, known bool) []versionIssue {
	if !known {
		return nil
	}
	var blocking, advisory []versionIssue
	for _, key := range sortedKeys(merged) {
		ov, ok := optionVersionOf(key)
		if !ok {
			continue
		}
		if ov.RemovedMajor > 0 && v.AtLeast(ov.RemovedMajor, ov.RemovedMinor) {
			blocking = append(blocking, versionIssue{Blocking: true, Message: fmt.Sprintf(
				`%s（%s）在 Docker %d.%d 已被移除，当前版本 %s 下继续配置会导致守护进程拒绝启动，请从 daemon.json 中删除`,
				ov.Label, key, ov.RemovedMajor, ov.RemovedMinor, v.String())})
			continue
		}
		if ov.MinMajor > 0 && !v.AtLeast(ov.MinMajor, ov.MinMinor) {
			blocking = append(blocking, versionIssue{Blocking: true, Message: fmt.Sprintf(
				`%s（%s）需要 Docker %d.%d 及以上，当前版本 %s 不支持该字段，重启后守护进程将无法启动：%s`,
				ov.Label, key, ov.MinMajor, ov.MinMinor, v.String(), ov.Note)})
			continue
		}
		if ov.DeprecatedMajor > 0 && v.AtLeast(ov.DeprecatedMajor, ov.DeprecatedMinor) {
			advisory = append(advisory, versionIssue{Message: fmt.Sprintf(
				`%s（%s）自 Docker %d.%d 起已废弃：%s`,
				ov.Label, key, ov.DeprecatedMajor, ov.DeprecatedMinor, ov.Note)})
		}
	}
	return append(blocking, advisory...)
}

// optionApplicability 单字段在当前版本下的适用性（下发给界面做展示 / 禁用）。
type optionApplicability struct {
	// Applicable 当前版本是否可用（引入版本已到、且未被移除）
	Applicable bool
	// Deprecated 当前版本下是否已废弃（仍可用但不建议）
	Deprecated bool
	// Reason 不适用的原因（applicable 为 true 且未废弃时为空）
	Reason string
	// MinVersion 引入版本文本（无版本边界时为空）
	MinVersion string
	// Note 版本边界说明
	Note string
}

// applicabilityOf 计算字段在给定版本下的适用性。
//
// 版本未知（known=false）时一律标记为「可用」：不知道就不能禁用 ——
// 把开关灰掉比让用户自己判断更容易造成误解（他会以为面板坏了）。
func applicabilityOf(key string, v DockerVersion, known bool) optionApplicability {
	ov, ok := optionVersionOf(key)
	if !ok {
		return optionApplicability{Applicable: true}
	}
	item := optionApplicability{
		Applicable: true,
		Note:       ov.Note,
	}
	if ov.MinMajor > 0 {
		item.MinVersion = fmt.Sprintf(`%d.%d`, ov.MinMajor, ov.MinMinor)
	}
	if !known {
		return item
	}
	switch {
	case ov.RemovedMajor > 0 && v.AtLeast(ov.RemovedMajor, ov.RemovedMinor):
		item.Applicable = false
		item.Reason = fmt.Sprintf(`Docker %s 已移除该配置项，请勿继续写入`, v.String())
	case ov.MinMajor > 0 && !v.AtLeast(ov.MinMajor, ov.MinMinor):
		item.Applicable = false
		item.Reason = fmt.Sprintf(`需要 Docker %s 及以上，当前 %s 不支持`, item.MinVersion, v.String())
	case ov.DeprecatedMajor > 0 && v.AtLeast(ov.DeprecatedMajor, ov.DeprecatedMinor):
		item.Deprecated = true
		item.Reason = fmt.Sprintf(`Docker %s 起已废弃，仍可用但不建议`, v.String())
	}
	return item
}

// sortedKeys map 键排序（遍历顺序稳定，报错信息才不会每次不一样）
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// engineVersionOf 读取引擎版本串（复用状态查询里已建立的连接）。
//
// 与 EngineVersion 的区别：这里不新建连接、不报错 —— 状态页要的是「有就带上，
// 没有就留空」，而不是因为版本读不到就让整页状态失败。
func (s *Service) engineVersionOf(ctx context.Context, cli *client.Client) string {
	res, err := cli.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		return ``
	}
	return res.Version
}

// annotateVersionSupport 为状态汇总与每个配置项补上版本维度：
// 引擎版本、是否达标，以及各字段在当前版本下是否可用 / 已废弃。
//
// 版本未知时一律「不拦」：VersionSupported 记 true、字段全记可用，
// 并在 VersionNote 里说明「版本未知」——不知道就不下结论。
func annotateVersionSupport(status *DaemonStatus, engineVersion string) {
	status.EngineVersion = engineVersion
	version, err := parseDockerVersion(engineVersion)
	known := err == nil && version.Known()
	if !known {
		status.VersionSupported = true
		status.VersionNote = `未能获取 Docker 版本，未做配置项版本校验（不影响配置读取与保存）`
		status.Items = annotateItemsVersion(status.Items, DockerVersion{}, false)
		return
	}
	// 最低版本判断只在 checkMinVersion 一处：保存校验、重启预检、状态展示
	// 三处对「多少版本算够」必须给同一个答案。
	minErr := checkMinVersion(version, true)
	status.VersionSupported = minErr == nil
	if minErr != nil {
		status.VersionNote = minErr.Error() + `，建议升级 Docker`
	}
	status.Items = annotateItemsVersion(status.Items, version, true)
}

// annotateItemsVersion 把版本适用性写进每个配置项（界面据此禁用 / 标注）。
func annotateItemsVersion(items []ItemStatus, v DockerVersion, known bool) []ItemStatus {
	for i := range items {
		item := applicabilityOf(items[i].Key, v, known)
		items[i].Applicable = item.Applicable
		items[i].Deprecated = item.Deprecated
		items[i].MinVersion = item.MinVersion
		items[i].VersionNote = item.Note
		if strings.Compare(item.Reason, ``) != 0 {
			// 版本冲突的说明优先于原来的生效说明：它决定「这项还能不能动」
			if strings.Compare(items[i].Note, ``) != 0 {
				items[i].Note = item.Reason + `；` + items[i].Note
			} else {
				items[i].Note = item.Reason
			}
		}
	}
	return items
}
