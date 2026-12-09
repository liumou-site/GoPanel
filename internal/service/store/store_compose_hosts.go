// store_compose_hosts.go 关联本机 / 宿主机数据库实例时的编排连通性保障：
// 注入的连接地址 host.docker.internal 依赖 Docker 的 host-gateway 解析，
// 面板自动为编排文件每个服务补写 extra_hosts 映射（已声明的服务跳过），
// 应用模板无需自行声明。YAML 解析失败时返回错误，由调用方降级为警告。
package service

import (
	"fmt"
	"strings"

	databasemodel "cnb.cool/liumou178/GoPanel/internal/model/database"
	"gopkg.in/yaml.v3"
)

// storeDBHostAlias 注入给应用容器的数据库连接主机名（配合 host-gateway 映射）
const storeDBHostAlias = `host.docker.internal`

// storeDBGatewayMapping host-gateway 的 extra_hosts 条目（compose map/list 两种形态通用）
const storeDBGatewayMapping = `host.docker.internal:host-gateway`

// storeNeedsHostGateway 判断本次关联中是否存在需要 host-gateway 映射的实例
// （本机容器 / 宿主机实例注入的 host.docker.internal 依赖该映射）
func storeNeedsHostGateway(res []*storeDatabaseResolve) bool {
	for _, one := range res {
		if strings.Compare(one.link.From, databasemodel.FromRemote) != 0 {
			return true
		}
	}
	return false
}

// ensureStoreExtraHosts 为编排文件中尚未声明 host.docker.internal 的服务补写
// extra_hosts 的 host-gateway 映射（值保留原有条目）。无 services 段或全部
// 服务已声明时原样返回。
func ensureStoreExtraHosts(composeText string) (string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, err
	}
	services, ok := doc[`services`].(map[string]any)
	if !ok || len(services) == 0 {
		return composeText, nil
	}
	patched := false
	for _, raw := range services {
		service, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		existing, has := service[`extra_hosts`]
		if !has || existing == nil {
			service[`extra_hosts`] = []any{storeDBGatewayMapping}
			patched = true
			continue
		}
		switch hosts := existing.(type) {
		case map[string]any:
			if _, ok := hosts[storeDBHostAlias]; !ok {
				hosts[storeDBHostAlias] = `host-gateway`
				patched = true
			}
		case []any:
			if !hostAliasDeclared(hosts) {
				service[`extra_hosts`] = append(hosts, storeDBGatewayMapping)
				patched = true
			}
		default:
			return ``, fmt.Errorf(`extra_hosts 字段类型 %T 不受支持`, existing)
		}
	}
	if !patched {
		return composeText, nil
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, err
	}
	return string(out), nil
}

// hostAliasDeclared 列表形态的 extra_hosts 是否已声明 host.docker.internal
func hostAliasDeclared(entries []any) bool {
	for _, item := range entries {
		if s, ok := item.(string); ok && len(s) >= len(storeDBHostAlias) && strings.Compare(s[:len(storeDBHostAlias)], storeDBHostAlias) == 0 {
			return true
		}
	}
	return false
}
