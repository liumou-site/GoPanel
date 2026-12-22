// store_network_official_runtime.go 安装 / 更新前的网络准备。
//
// 商店安装默认使用引擎默认网络（编排不写自定义网络）；向导里选择了
// gopanel-net 时由面板按引擎网段创建（external 引用，见 applyStoreNetworkChoice），
// 选择其它已存在网络时只做存在性校验。统一由面板准备网络还有两个好处：
// 网络不属于任何一个 compose 项目，卸载某个应用不会把其它应用的网络一起删掉；
// 所有接入 gopanel-net 的应用共享同一网段与网关，排障时
// `docker network inspect gopanel-net` 就能看到全部接入容器。
package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"gopkg.in/yaml.v3"
)

// storeOfficialNetworkTimeout 网络查询 / 创建命令的超时（秒）。
const storeOfficialNetworkTimeout = 60

// taskStepPrepareNetworks 安装 / 更新前的网络准备步骤：
//   - 应用作者声明的网络按声明创建并校验驱动 / 网段 / 网关，不一致且无容器
//     引用时删除重建，有容器引用时拦截安装；
//   - gopanel-net 由面板按引擎网段创建（含回退）；
//   - 其它网络（安装向导选中的系统网络）必须已存在，列表来自目标引擎。
func (s *StoreService) taskStepPrepareNetworks(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if tc.plan == nil || strings.Compare(tc.plan.Compose, ``) == 0 {
			r.Logf(`应用没有编排文件，跳过网络准备`)
			return nil
		}
		names := storeComposeNetworkNames(tc.plan.Compose)
		if len(names) == 0 {
			r.Logf(`编排未引用自定义网络（使用引擎默认网络），跳过`)
			return nil
		}
		composeNetworks := make(map[string]struct{}, len(names))
		for _, name := range names {
			composeNetworks[name] = struct{}{}
		}
		handled := make(map[string]struct{})
		if tc.spec != nil {
			chosen := applyStoreNetworkChoice(tc.spec.Networks, tc.req.Network)
			appNets := renderStoreNetworks(storeAuthorNetworks(chosen), tc.plan.Vars)
			for _, want := range uniqueStoreAppNetworkExpects(appNets) {
				if _, ok := composeNetworks[want.Name]; !ok {
					continue
				}
				if err := ensureStoreAppNetwork(ctx, r, want); err != nil {
					return err
				}
				handled[want.Name] = struct{}{}
			}
		}
		for _, name := range names {
			if _, ok := handled[name]; ok {
				continue
			}
			if strings.Compare(name, OfficialStoreNetworkName) == 0 {
				if err := ensureStoreOfficialNetwork(ctx, r); err != nil {
					return err
				}
				continue
			}
			exists, err := storeNetworkNameExists(ctx, r, name)
			if err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf(`容器网络 %s 不存在，请先在「容器管理 → 网络」创建后再安装`, name)
			}
			r.Logf(`容器网络已存在：%s`, name)
		}
		return nil
	}
}

// storeComposeNetworkNames 列出编排顶层 networks 键名（YAML 解析失败返回空）。
func storeComposeNetworkNames(compose string) []string {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(compose), &doc); err != nil {
		return nil
	}
	nets, _ := doc[`networks`].(map[string]any)
	names := make([]string, 0, len(nets))
	for name := range nets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// storeNetworkNameExists 检查指定名称的网络是否已存在。
func storeNetworkNameExists(ctx context.Context, r *tasksvc.Runner, name string) (bool, error) {
	args := storeDockerArgs(
		`network`, `ls`,
		`--filter`, `name=^`+name+`$`,
		`--format`, `{{.Name}}`,
	)
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, args...)
	if res.Err != nil {
		return false, gcsexec.ErrorWithOutput(res.Err, res.Output)
	}
	return strings.Compare(strings.TrimSpace(res.Output), name) == 0, nil
}

// storeOfficialNetworkKind 返回当前默认容器引擎的类型（docker / kiri / podman …）。
// 解析失败返回空串，由 officialStoreNetworkRange 按 Docker 处理——网络创建随后
// 会打到宿主默认端点，网段仍需是确定的 172 段。
func storeOfficialNetworkKind() string {
	_, kind, err := containersvc.ResolveEndpoint()
	if err != nil {
		return ``
	}
	return strings.ToLower(strings.TrimSpace(kind))
}

// ensureStoreOfficialNetwork 确保 gopanel-net 存在，且网段符合当前引擎的规范。
//
//   - 不存在：按引擎固定网段创建（Docker 172.1 / Kiri 172.2 / Podman 172.3）；
//   - 已存在且网段符合：原样复用；
//   - 已存在但是面板写过的旧网段（10.99 / 172.30 / 其它引擎的段）：删除后按当前
//     引擎的网段重建；删除失败说明正被容器使用，本次沿用旧网段并提示；
//   - 已存在且是用户自建的其它网段：不删不改，只提示。
//
// 固定网段被宿主机其它网络占用（引擎报 Pool overlaps）时回退到自动分配，
// 网络名仍然是 gopanel-net，应用只按名称接入，不依赖具体 IP，因此不影响使用。
func ensureStoreOfficialNetwork(ctx context.Context, r *tasksvc.Runner) error {
	subnet, gateway := officialStoreNetworkRange(storeOfficialNetworkKind())
	listArgs := storeDockerArgs(
		`network`, `ls`,
		`--filter`, `name=^`+OfficialStoreNetworkName+`$`,
		`--format`, `{{.Name}}`,
	)
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, listArgs...)
	if res.Err == nil && strings.Compare(strings.TrimSpace(res.Output), OfficialStoreNetworkName) == 0 {
		current := storeOfficialNetworkSubnet(ctx, r)
		switch {
		case strings.Compare(current, ``) == 0 || strings.Compare(current, subnet) == 0:
			r.Logf(`GoPanel 默认网络已存在：%s（子网 %s）`, OfficialStoreNetworkName, current)
			return nil
		case !isOfficialStoreNetworkSubnet(current):
			r.Logf(`GoPanel 默认网络 %s 使用了非面板网段 %s，保持原样；如需统一为 %s 请手动重建`,
				OfficialStoreNetworkName, current, subnet)
			return nil
		default:
			if detail, ok := removeStoreOfficialNetwork(ctx, r); !ok {
				r.Logf(`GoPanel 默认网络仍是旧网段 %s，但正被容器使用（%s），本次沿用旧网段；`+
					`停止相关应用后再次安装会按 %s 重建`,
					current, detail, subnet)
				return nil
			}
			r.Logf(`已删除旧网段的 GoPanel 默认网络（%s），准备按当前引擎网段 %s 重建`,
				current, subnet)
		}
	}
	createArgs := storeDockerArgs(
		`network`, `create`,
		`--driver`, `bridge`,
		`--subnet`, subnet,
		`--gateway`, gateway,
		OfficialStoreNetworkName,
	)
	createRes := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, createArgs...)
	if createRes.Err == nil {
		r.Logf(`已创建 GoPanel 默认网络：%s（%s，网关 %s）`,
			OfficialStoreNetworkName, subnet, gateway)
		return nil
	}
	// 并发安装时另一个任务可能刚创建完，复查一次再决定是否回退 / 失败。
	if storeOfficialNetworkExists(ctx, r, listArgs) {
		r.Logf(`GoPanel 默认网络已由并发安装创建：%s`, OfficialStoreNetworkName)
		return nil
	}
	// 固定网段被占用（典型：宿主机已有同网段网络）时，不阻断安装：让引擎从
	// 空闲地址池分配，网络名与接入关系保持不变。
	fallbackArgs := storeDockerArgs(
		`network`, `create`,
		`--driver`, `bridge`,
		OfficialStoreNetworkName,
	)
	fallbackRes := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, fallbackArgs...)
	if fallbackRes.Err == nil {
		r.Logf(`GoPanel 默认网络固定网段 %s 被占用，已改用引擎空闲地址池创建 %s`,
			subnet, OfficialStoreNetworkName)
		return nil
	}
	if storeOfficialNetworkExists(ctx, r, listArgs) {
		r.Logf(`GoPanel 默认网络已由并发安装创建：%s`, OfficialStoreNetworkName)
		return nil
	}
	out := strings.TrimSpace(createRes.Output)
	if strings.Compare(out, ``) == 0 {
		out = strings.TrimSpace(fallbackRes.Output)
	}
	return fmt.Errorf(`创建 GoPanel 默认网络 %s 失败: %w（命令输出: %s）`,
		OfficialStoreNetworkName, fallbackRes.Err, out)
}

// removeStoreOfficialNetwork 删除旧网段的 gopanel-net，返回失败原因（成功时为空）。
// 网络仍有容器接入时引擎会拒绝删除，调用方据此沿用旧网段而不是阻断安装。
func removeStoreOfficialNetwork(ctx context.Context, r *tasksvc.Runner) (string, bool) {
	args := storeDockerArgs(`network`, `rm`, OfficialStoreNetworkName)
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, args...)
	if res.Err == nil {
		return ``, true
	}
	detail := strings.TrimSpace(res.Output)
	if strings.Compare(detail, ``) == 0 {
		detail = res.Err.Error()
	}
	return detail, false
}

// storeOfficialNetworkExists 复查网络是否已经存在（并发安装的竞态兜底）。
func storeOfficialNetworkExists(ctx context.Context, r *tasksvc.Runner, listArgs []string) bool {
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, listArgs...)
	return res.Err == nil && strings.Compare(strings.TrimSpace(res.Output), OfficialStoreNetworkName) == 0
}

// storeOfficialNetworkSubnet 读取现有 gopanel-net 的 IPv4 子网；查询失败返回空串，
// 由调用方按「无子网信息」处理（网络已经可用，不因查询失败阻断安装）。
func storeOfficialNetworkSubnet(ctx context.Context, r *tasksvc.Runner) string {
	args := storeDockerArgs(
		`network`, `inspect`,
		`--format`, `{{range .IPAM.Config}}{{.Subnet}} {{end}}`,
		OfficialStoreNetworkName,
	)
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, args...)
	if res.Err != nil {
		return ``
	}
	fields := strings.Fields(res.Output)
	if len(fields) == 0 {
		return ``
	}
	return fields[0]
}
