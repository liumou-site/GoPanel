// store_ports_inject_test.go 安装向导删除端口映射：编排裁剪与端口占用检查口径。
package service

import (
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"

	"gopkg.in/yaml.v3"
)

const storePortDeleteCompose = `services:
  app:
    image: demo
    ports:
      - "${WEB_PORT}:12307"
      - "${FTP_PORT}:21"
      - "${DNS_PORT}:5353/udp"
  db:
    image: db
    ports:
      - "3306:3306"
`

func storePortDeleteDeclared() []StorePort {
	return []StorePort{
		{Host: `${WEB_PORT}`, Container: `12307`, Protocol: `tcp`},
		{Host: `${FTP_PORT}`, Container: `21`, Protocol: `tcp`},
		{Host: `${DNS_PORT}`, Container: `5353`, Protocol: `udp`},
	}
}

// TestInjectStorePortsRemovesDeletedMappings 删除端口行后，只移除应用声明的对应
// 映射，边车服务端口原样保留；保留的映射不重写文件。
func TestInjectStorePortsRemovesDeletedMappings(t *testing.T) {
	declared := storePortDeleteDeclared()
	submitted := []StoreApplyPort{{Host: `${WEB_PORT}`, Container: `12307`, Protocol: `tcp`}}
	out, removed, err := injectStorePorts(storePortDeleteCompose, declared, submitted)
	if err != nil {
		t.Fatalf("裁剪端口映射失败: %v", err)
	}
	if len(removed) != 2 || !strings.Contains(strings.Join(removed, `、`), `21/tcp`) {
		t.Fatalf("删除提示不符: %v", removed)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("裁剪结果不是合法 YAML: %v", err)
	}
	services := doc[`services`].(map[string]any)
	appPorts := services[`app`].(map[string]any)[`ports`].([]any)
	if len(appPorts) != 1 || !strings.Contains(appPorts[0].(string), `12307`) {
		t.Fatalf("应只保留 Web 端口映射: %#v", appPorts)
	}
	dbPorts := services[`db`].(map[string]any)[`ports`].([]any)
	if len(dbPorts) != 1 || !strings.Contains(dbPorts[0].(string), `3306`) {
		t.Fatalf("边车端口不应被删除: %#v", dbPorts)
	}

	// 未删除任何行时原样返回，不触发 YAML 重排 / 注释丢失
	same, none, err := injectStorePorts(storePortDeleteCompose, declared, []StoreApplyPort{
		{Host: `${WEB_PORT}`, Container: `12307`, Protocol: `tcp`},
		{Host: `${FTP_PORT}`, Container: `21`, Protocol: `tcp`},
		{Host: `${DNS_PORT}`, Container: `5353`, Protocol: `udp`},
	})
	if err != nil || len(none) != 0 || strings.Compare(same, storePortDeleteCompose) != 0 {
		t.Fatalf("保留全部端口时不应改写编排: err=%v removed=%v", err, none)
	}
}

// TestInjectStorePortsAllDeleted 全部端口行删除时移除应用声明的所有映射，
// 但仍保留应用未声明的边车端口。
func TestInjectStorePortsAllDeleted(t *testing.T) {
	out, removed, err := injectStorePorts(storePortDeleteCompose, storePortDeleteDeclared(), []StoreApplyPort{})
	if err != nil || len(removed) != 3 {
		t.Fatalf("全部删除应移除 3 个声明端口: removed=%v err=%v", removed, err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("裁剪结果不是合法 YAML: %v", err)
	}
	services := doc[`services`].(map[string]any)
	if _, ok := services[`app`].(map[string]any)[`ports`]; ok {
		t.Fatalf("声明端口全部删除后不应保留空 ports 段")
	}
	if _, ok := services[`db`].(map[string]any)[`ports`]; !ok {
		t.Fatalf("边车端口应保留")
	}
}

// TestInjectStorePortsLongSyntax 兼容 compose 长语法（target / protocol）。
func TestInjectStorePortsLongSyntax(t *testing.T) {
	compose := `services:
  app:
    image: demo
    ports:
      - target: 8080
        published: "${WEB_PORT}"
        protocol: tcp
      - target: 9000
        published: "9000"
`
	declared := []StorePort{{Host: `${WEB_PORT}`, Container: `8080`, Protocol: `tcp`}}
	out, removed, err := injectStorePorts(compose, declared, []StoreApplyPort{{Host: `${WEB_PORT}`, Container: `8080`, Protocol: `tcp`}})
	if err != nil || len(removed) != 0 || strings.Compare(out, compose) != 0 {
		t.Fatalf("长语法保留端口不应改写: removed=%v err=%v", removed, err)
	}
	out, removed, err = injectStorePorts(compose, declared, []StoreApplyPort{})
	if err != nil || len(removed) != 1 || strings.Contains(out, `target: 8080`) {
		t.Fatalf("长语法删除失败: removed=%v err=%v\n%s", removed, err, out)
	}
	if !strings.Contains(out, `target: 9000`) {
		t.Fatalf("未声明端口不应被删除:\n%s", out)
	}
}

// TestInjectStorePortsLegacyRequest 旧版请求没有容器端口时不做裁剪，避免把
// 全部映射误删。
func TestInjectStorePortsLegacyRequest(t *testing.T) {
	out, removed, err := injectStorePorts(storePortDeleteCompose, storePortDeleteDeclared(), []StoreApplyPort{{Host: `8080`}})
	if err != nil || len(removed) != 0 || strings.Compare(out, storePortDeleteCompose) != 0 {
		t.Fatalf("旧版请求应原样返回: removed=%v err=%v", removed, err)
	}
}

// TestBuildInstallPlanPrunesDeletedPort 安装计划采用剩余端口行：被删除的映射
// 不进入 compose，且不再对已删除端口做占用检查。
func TestBuildInstallPlanPrunesDeletedPort(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	stubVersionTags(t, nil, errTestVersionTags{})
	stubStorePortProbe(t, map[string]bool{`tcp/21`: true}, `other-app`, false)
	spec := `
schema  = "gopanel.store/v1"
ident   = "demo"
name    = "Demo"
version = "1.0.0"
compose = '''
services:
  app:
    image: demo:${STORE_IMAGE_TAG}
    ports:
      - "${WEB_PORT}:8080"
      - "${FTP_PORT}:21"
'''
[[options]]
name = "WEB_PORT"
label = "Web 端口"
type = "port"
default = "8080"
[[options]]
name = "FTP_PORT"
label = "FTP 端口"
type = "port"
default = "21"
[[ports]]
host = "${WEB_PORT}"
container = "8080"
[[ports]]
host = "${FTP_PORT}"
container = "21"
`
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{
		Ident: `demo`,
		Ports: []StoreApplyPort{{Host: `${WEB_PORT}`, Container: `8080`, Protocol: `tcp`}},
	})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if strings.Contains(plan.Compose, `FTP_PORT`) || strings.Contains(plan.Compose, `:21"`) {
		t.Fatalf("被删除的 FTP 映射不应留在编排中:\n%s", plan.Compose)
	}
	if !strings.Contains(plan.Compose, `WEB_PORT`) {
		t.Fatalf("保留的 Web 映射应留在编排中:\n%s", plan.Compose)
	}
	if len(plan.PortConflicts) != 0 {
		t.Fatalf("被删除端口的冲突不应阻断安装: %+v", plan.PortConflicts)
	}
	found := false
	for _, warning := range plan.Warnings {
		if strings.Contains(warning, `删除 1 个端口映射`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("应提示已删除的端口映射: %+v", plan.Warnings)
	}
}

// TestResolveStorePortChecksSubmittedOverridesSpec 提交端口行时只检查剩余端口；
// 空数组表示全部删除，不再回退到应用声明。
func TestResolveStorePortChecksSubmittedOverridesSpec(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
compose = "services: {}\n"
[[ports]]
host      = "5353"
container = "53"
protocol  = "udp"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	if checks := resolveStorePortChecks(spec, &StoreApplyRequest{Ports: []StoreApplyPort{}}, nil); len(checks) != 0 {
		t.Fatalf("全部删除后不应检查声明端口: %+v", checks)
	}
	checks := resolveStorePortChecks(spec, &StoreApplyRequest{Ports: []StoreApplyPort{{Host: `8080`, Protocol: `tcp`}}}, nil)
	if len(checks) != 1 || checks[0].Port != 8080 {
		t.Fatalf("提交端口行应覆盖声明默认值: %+v", checks)
	}
}
