// store_healthcheck_inject.go 健康检查注入：把应用描述 [[healthchecks]] 声明
// 写入编排文件对应服务的 healthcheck 段。模板已自带 healthcheck 的服务跳过
// （模板优先）；服务不存在时给出告警。注入发生在 ${VAR} 模板渲染之后，
// 因此声明中的端口等字段可引用安装参数（如 ${BACKEND_PORT}）。
package service

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// renderStoreHealthChecks 对声明中的可模板字段应用 ${VAR} 渲染（在编排渲染后、
// 注入前调用），端口等字段即可引用安装参数（如 port = "${BACKEND_PORT}"）。
func renderStoreHealthChecks(hcs []StoreHealthCheck, vars map[string]string) []StoreHealthCheck {
	out := make([]StoreHealthCheck, 0, len(hcs))
	for _, hc := range hcs {
		hc.Service = RenderStoreTemplate(hc.Service, vars)
		hc.Type = RenderStoreTemplate(hc.Type, vars)
		hc.Port = RenderStoreTemplate(hc.Port, vars)
		hc.Path = RenderStoreTemplate(hc.Path, vars)
		hc.Host = RenderStoreTemplate(hc.Host, vars)
		hc.Command = RenderStoreTemplate(hc.Command, vars)
		out = append(out, hc)
	}
	return out
}

// injectStoreHealthChecks 把健康检查声明注入编排文件：返回注入后的内容与告警。
// 声明为空时原样返回；端口引用 ${VAR} 的声明需在渲染后调用——渲染为空串或
// 非数值的 http 声明会被跳过并告警。
func injectStoreHealthChecks(composeText string, hcs []StoreHealthCheck) (string, []string, error) {
	if len(hcs) == 0 {
		return composeText, nil, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(composeText), &doc); err != nil {
		return ``, nil, err
	}
	services, ok := doc[`services`].(map[string]any)
	if !ok || len(services) == 0 {
		return composeText, []string{`健康检查注入跳过：编排文件缺少 services 段`}, nil
	}
	warnings := make([]string, 0, len(hcs))
	patched := false
	for _, hc := range hcs {
		raw, ok := services[hc.Service]
		if !ok {
			warnings = append(warnings, fmt.Sprintf(`健康检查注入跳过：编排中不存在服务 %s`, hc.Service))
			continue
		}
		svc, ok := raw.(map[string]any)
		if !ok {
			warnings = append(warnings, fmt.Sprintf(`健康检查注入跳过：服务 %s 结构异常`, hc.Service))
			continue
		}
		if _, exists := svc[`healthcheck`]; exists {
			warnings = append(warnings, fmt.Sprintf(`服务 %s 已在编排中自带 healthcheck，健康检查声明已忽略（模板优先）`, hc.Service))
			continue
		}
		test, err := storeHealthCheckTest(hc)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf(`服务 %s 健康检查注入跳过：%v`, hc.Service, err))
			continue
		}
		block := map[string]any{
			`test`:     []any{"CMD-SHELL", test},
			`interval`: fmt.Sprintf(`%ds`, hc.Interval),
			`timeout`:  fmt.Sprintf(`%ds`, hc.Timeout),
			`retries`:  hc.Retries,
		}
		if hc.StartPeriod > 0 {
			block[`start_period`] = fmt.Sprintf(`%ds`, hc.StartPeriod)
		}
		svc[`healthcheck`] = block
		patched = true
	}
	if !patched {
		return composeText, warnings, nil
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ``, warnings, err
	}
	return string(out), warnings, nil
}

// storeHealthCheckTest 生成 healthcheck 的 test 命令文本：
//   - http：优先 wget（busybox/alpine 镜像内置），缺失时回退 curl，
//     两者都不可用或探测失败均判失败；
//   - cmd：声明命令原样执行（在容器内）。
func storeHealthCheckTest(hc StoreHealthCheck) (string, error) {
	switch hc.Type {
	case `cmd`:
		if strings.Compare(strings.TrimSpace(hc.Command), ``) == 0 {
			return ``, fmt.Errorf(`cmd 类型缺少探测命令`)
		}
		return hc.Command, nil
	case `http`:
		port := strings.TrimSpace(hc.Port)
		if strings.Compare(port, ``) == 0 || !isStoreDigits(port) {
			return ``, fmt.Errorf(`http 类型探测端口无效（%q）`, hc.Port)
		}
		host := hc.Host
		if strings.Compare(host, ``) == 0 {
			host = `127.0.0.1`
		}
		path := hc.Path
		if strings.Compare(path, ``) == 0 {
			path = `/health`
		} else if !strings.HasPrefix(path, `/`) {
			path = `/` + path
		}
		url := fmt.Sprintf(`http://%s:%s%s`, host, port, path)
		return fmt.Sprintf(`wget -q -O /dev/null -T %[2]d %[1]s || curl -fsS -m %[2]d %[1]s || exit 1`, url, hc.Timeout), nil
	default:
		return ``, fmt.Errorf(`不支持的健康检查类型 %q`, hc.Type)
	}
}
