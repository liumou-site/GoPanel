// store_network_official_runtime.go 官方商店默认网络的运行期准备。
//
// 官方应用描述里的 gopanel-net 是 external 网络：编排只引用、不创建。
// 面板在安装 / 更新启动容器前必须先把这条网络建好，否则 compose 会报
// 「network gopanel-net declared as external, but could not be found」。
// 统一由面板创建还有两个好处：网络不属于任何一个 compose 项目，卸载某个
// 应用不会把其它应用的网络一起删掉；所有应用共享同一网段与网关，排障时
// `docker network inspect gopanel-net` 就能看到全部接入容器。
package service

import (
	"context"
	"fmt"
	"strings"

	containersvc "cnb.cool/liumou178/GoPanel/internal/service/container"
	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"

	"gopkg.in/yaml.v3"
)

// storeOfficialNetworkTimeout 网络查询 / 创建命令的超时（秒）。
const storeOfficialNetworkTimeout = 60

// taskStepOfficialNetwork 安装 / 更新前的 GoPanel 默认网络准备步骤。
// 编排没有使用 gopanel-net 时只记一行跳过日志，不影响作者自定义网络的应用。
func (s *StoreService) taskStepOfficialNetwork(tc *storeTaskContext) tasksvc.StepFunc {
	return func(ctx context.Context, r *tasksvc.Runner) error {
		if tc.plan == nil || tc.plan.Compose == `` {
			r.Logf(`应用没有编排文件，跳过 GoPanel 默认网络准备`)
			return nil
		}
		if !storeComposeUsesOfficialNetwork(tc.plan.Compose) {
			r.Logf(`编排未使用 GoPanel 默认网络 %s，跳过`, OfficialStoreNetworkName)
			return nil
		}
		return ensureStoreOfficialNetwork(ctx, r)
	}
}

// storeComposeUsesOfficialNetwork 判断编排顶层是否声明了官方默认网络。
// 只看 networks 键是否存在：external 引用或作者手写的同名声明都需要网络已存在。
func storeComposeUsesOfficialNetwork(compose string) bool {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(compose), &doc); err != nil {
		return false
	}
	nets, _ := doc[`networks`].(map[string]any)
	_, ok := nets[OfficialStoreNetworkName]
	return ok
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
	if res.Err == nil && strings.TrimSpace(res.Output) == OfficialStoreNetworkName {
		current := storeOfficialNetworkSubnet(ctx, r)
		switch {
		case current == `` || current == subnet:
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
	if out == `` {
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
	if detail == `` {
		detail = res.Err.Error()
	}
	return detail, false
}

// storeOfficialNetworkExists 复查网络是否已经存在（并发安装的竞态兜底）。
func storeOfficialNetworkExists(ctx context.Context, r *tasksvc.Runner, listArgs []string) bool {
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, listArgs...)
	return res.Err == nil && strings.TrimSpace(res.Output) == OfficialStoreNetworkName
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
