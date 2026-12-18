// store_network_app_runtime_exec.go 应用注册网络的引擎侧查询、创建与重建执行。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	tasksvc "cnb.cool/liumou178/GoPanel/internal/service/task"
)

// inspectStoreNetwork 查询网络详情：不存在时 exists=false 且 err 为空。
func inspectStoreNetwork(ctx context.Context, r *tasksvc.Runner, name string) (bool, storeNetworkInspect, error) {
	var zero storeNetworkInspect
	exists, err := storeNetworkNameExists(ctx, r, name)
	if err != nil {
		return false, zero, err
	}
	if !exists {
		return false, zero, nil
	}
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, storeDockerArgs(`network`, `inspect`, name)...)
	if res.Err != nil {
		// 并发下网络刚被删除：复查一次按不存在处理。
		if still, err2 := storeNetworkNameExists(ctx, r, name); err2 == nil && !still {
			return false, zero, nil
		}
		detail := strings.TrimSpace(res.Output)
		if strings.Compare(detail, ``) == 0 {
			detail = res.Err.Error()
		}
		return false, zero, fmt.Errorf(`查询容器网络 %s 失败: %w（%s）`, name, res.Err, detail)
	}
	var list []storeNetworkInspect
	if err := json.Unmarshal([]byte(res.Output), &list); err != nil {
		return false, zero, fmt.Errorf(`解析容器网络 %s 详情失败: %w`, name, err)
	}
	if len(list) == 0 {
		return false, zero, nil
	}
	return true, list[0], nil
}

// createStoreAppNetwork 按应用声明创建网络；并发安装刚创建且配置一致时视为成功。
func createStoreAppNetwork(ctx context.Context, r *tasksvc.Runner, want storeNetworkExpect) error {
	args := []string{`network`, `create`, `--driver`, want.Driver}
	if strings.Compare(want.Subnet, ``) != 0 {
		args = append(args, `--subnet`, want.Subnet)
	}
	if strings.Compare(want.Gateway, ``) != 0 {
		args = append(args, `--gateway`, want.Gateway)
	}
	args = append(args, want.Name)
	res := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, storeDockerArgs(args...)...)
	if res.Err == nil {
		r.Logf(`已创建应用自定义网络：%s（驱动 %s，子网 %s，网关 %s）`,
			want.Name, want.Driver, storeNetworkDisplayValue(want.Subnet), storeNetworkDisplayValue(expectedStoreNetworkGateway(want)))
		return nil
	}
	if exists, got, err := inspectStoreNetwork(ctx, r, want.Name); err == nil && exists &&
		strings.Compare(storeNetworkConfigMismatch(got, want), ``) == 0 {
		r.Logf(`应用自定义网络已由并发安装创建：%s`, want.Name)
		return nil
	}
	detail := strings.TrimSpace(res.Output)
	if strings.Compare(detail, ``) == 0 {
		detail = res.Err.Error()
	}
	return fmt.Errorf(`创建应用自定义网络 %s 失败: %w（命令输出: %s）`, want.Name, res.Err, detail)
}

// storeNetworkDisplayValue 日志展示空配置占位。
func storeNetworkDisplayValue(value string) string {
	if strings.Compare(value, ``) == 0 {
		return `自动`
	}
	return value
}

// ensureStoreAppNetwork 确保应用注册网络存在且配置一致：
//   - 不存在：按声明创建；
//   - 已存在且一致：复用；
//   - 已存在但不一致且无容器引用：删除后按声明重建；
//   - 已存在但不一致且有容器引用：返回错误拦截安装。
func ensureStoreAppNetwork(ctx context.Context, r *tasksvc.Runner, want storeNetworkExpect) error {
	exists, info, err := inspectStoreNetwork(ctx, r, want.Name)
	if err != nil {
		return err
	}
	if !exists {
		return createStoreAppNetwork(ctx, r, want)
	}
	reason := storeNetworkConfigMismatch(info, want)
	if strings.Compare(reason, ``) == 0 {
		actualSubnet, actualGateway := storeNetworkInspectIPv4(info)
		r.Logf(`应用自定义网络已存在且配置一致：%s（子网 %s，网关 %s）`,
			want.Name, storeNetworkDisplayValue(actualSubnet), storeNetworkDisplayValue(actualGateway))
		return nil
	}
	containers := storeNetworkContainerNames(info)
	if len(containers) > 0 {
		return fmt.Errorf(`容器网络 %s 已存在但配置与应用声明不一致（%s），当前仍有 %d 个容器引用（%s）；`+
			`请先停止并移除引用容器后再安装`, want.Name, reason, len(containers), strings.Join(containers, `, `))
	}
	r.Logf(`容器网络 %s 配置不一致（%s），当前无容器引用，删除后按应用声明重建`, want.Name, reason)
	rmRes := r.Exec(ctx, storeOfficialNetworkTimeout, `docker`, storeDockerArgs(`network`, `rm`, want.Name)...)
	if rmRes.Err != nil {
		detail := strings.TrimSpace(rmRes.Output)
		if strings.Compare(detail, ``) == 0 {
			detail = rmRes.Err.Error()
		}
		return fmt.Errorf(`删除配置不一致的容器网络 %s 失败: %w（%s）`, want.Name, rmRes.Err, detail)
	}
	return createStoreAppNetwork(ctx, r, want)
}
