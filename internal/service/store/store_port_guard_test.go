// store_port_guard_test.go 安装前端口占用检查：端口解析、自身容器识别与
// 安装计划告警。
package service

import (
	"strconv"
	"strings"
	"testing"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// stubStorePortProbe 替换端口占用探测与占用者查询，返回还原函数。
func stubStorePortProbe(t *testing.T, busy map[string]bool, owner string, self bool) {
	t.Helper()
	oldBusy, oldOwners := storeHostPortBusy, storePortOwners
	t.Cleanup(func() {
		storeHostPortBusy, storePortOwners = oldBusy, oldOwners
	})
	storeHostPortBusy = func(port int, protocol string) bool {
		return busy[protocol+`/`+strconv.Itoa(port)]
	}
	storePortOwners = func(_ string) map[string]storePortOwner {
		if strings.Compare(owner, ``) == 0 {
			return nil
		}
		out := map[string]storePortOwner{}
		for key := range busy {
			parts := strings.SplitN(key, `/`, 2)
			if len(parts) != 2 {
				continue
			}
			out[parts[1]+`/`+parts[0]] = storePortOwner{Name: owner, Self: self}
		}
		return out
	}
}

// TestResolveStorePortChecks 端口解析：${VAR} 插值、去重、非法端口跳过；
// 提交端口行（安装向导剩余行）优先于应用声明默认值。
func TestResolveStorePortChecks(t *testing.T) {
	spec, err := ParseStoreApp([]byte(`
schema = "gopanel.store/v1"
ident = "demo"
name = "Demo"
compose = "services: {}\n"

[[ports]]
host      = "${HTTP_PORT}"
container = "80"

[[ports]]
host      = "5353"
container = "53"
protocol  = "udp"
`))
	if err != nil {
		t.Fatalf("解析应用描述失败: %v", err)
	}
	vars := map[string]string{`HTTP_PORT`: `18080`}
	checks := resolveStorePortChecks(spec, &StoreApplyRequest{}, vars)
	if len(checks) != 2 {
		t.Fatalf("应解析出 2 个端口: %+v", checks)
	}
	if checks[0].Port != 18080 || strings.Compare(checks[0].Protocol, `tcp`) != 0 {
		t.Fatalf("默认端口插值错误: %+v", checks[0])
	}
	if checks[1].Port != 5353 || strings.Compare(checks[1].Protocol, `udp`) != 0 {
		t.Fatalf("udp 端口解析错误: %+v", checks[1])
	}
	// 请求端口（安装向导可改 / 可删）覆盖声明默认值，并过滤非法值与重复项
	merged := resolveStorePortChecks(spec, &StoreApplyRequest{Ports: []StoreApplyPort{
		{Host: `8080`, Protocol: `tcp`},
		{Host: `8080`, Protocol: `TCP`},
		{Host: `not-a-port`},
	}}, vars)
	if len(merged) != 1 || merged[0].Port != 8080 {
		t.Fatalf("请求端口应覆盖应用声明并去重: %+v", merged)
	}
}

// TestStorePortConflicts 冲突判定：其它容器占用、宿主机进程占用、自身容器放行。
func TestStorePortConflicts(t *testing.T) {
	stubStorePortProbe(t, map[string]bool{`tcp/6379`: true}, `other-app`, false)
	conflicts := storePortConflicts(`demo`, []storePortCheck{{Port: 6379, Protocol: `tcp`}})
	if len(conflicts) != 1 || !strings.Contains(conflicts[0], `容器 other-app`) {
		t.Fatalf("其它容器占用应报告冲突: %+v", conflicts)
	}

	// 自身容器占用（重装 / 修复）不算冲突
	stubStorePortProbe(t, map[string]bool{`tcp/6379`: true}, `demo`, true)
	if conflicts := storePortConflicts(`demo`, []storePortCheck{{Port: 6379, Protocol: `tcp`}}); len(conflicts) != 0 {
		t.Fatalf("自身容器占用不应报冲突: %+v", conflicts)
	}

	// 非容器进程占用
	stubStorePortProbe(t, map[string]bool{`udp/5353`: true}, ``, false)
	conflicts = storePortConflicts(`demo`, []storePortCheck{{Port: 5353, Protocol: `udp`}})
	if len(conflicts) != 1 || !strings.Contains(conflicts[0], `宿主机进程`) {
		t.Fatalf("宿主机进程占用应报告冲突: %+v", conflicts)
	}
}

// TestParseStorePortMapping 容器端口摘要解析。
func TestParseStorePortMapping(t *testing.T) {
	cases := []struct {
		raw      string
		port     int
		protocol string
		ok       bool
	}{
		{`6379:6379/tcp`, 6379, `tcp`, true},
		{`127.0.0.1:8080:80/tcp`, 8080, `tcp`, true},
		{`53/udp`, 0, ``, false},
		{`bad`, 0, ``, false},
	}
	for _, item := range cases {
		port, protocol, ok := parseStorePortMapping(item.raw)
		if ok != item.ok || port != item.port || strings.Compare(protocol, item.protocol) != 0 {
			t.Fatalf(`解析 %q 结果不符: %d %q %v`, item.raw, port, protocol, ok)
		}
	}
}

// TestStoreContainerBelongsToApp 容器名归属判定。
func TestStoreContainerBelongsToApp(t *testing.T) {
	for _, name := range []string{`demo`, `demo-db`, `demo_worker`} {
		if !storeContainerBelongsToApp(name, `demo`) {
			t.Fatalf(`%s 应属于应用 demo`, name)
		}
	}
	for _, name := range []string{`demo2`, `other-demo`, ``} {
		if storeContainerBelongsToApp(name, `demo`) {
			t.Fatalf(`%s 不应属于应用 demo`, name)
		}
	}
}

// TestApplyStoreTaskRejectsPortConflictBeforeCreatingTask 点击开始安装时必须同步
// 拦截端口冲突：返回 400 错误，不创建任务、不进入第三步。
func TestApplyStoreTaskRejectsPortConflictBeforeCreatingTask(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	stubStorePortProbe(t, map[string]bool{`tcp/21`: true}, `other-app`, false)
	spec := `
schema  = "gopanel.store/v1"
ident   = "share-go"
name    = "share-go"
compose = '''
services:
  app:
    image: demo
    ports:
      - "21:21"
'''
[[ports]]
host      = "21"
container = "21"
`
	app := &storedata.App{Ident: `share-go`, Name: `share-go`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	_, err := (&StoreService{}).ApplyStoreTask(app, &StoreApplyRequest{
		Ident: `share-go`,
		Type:  StoreTypeDocker,
	})
	if err == nil || !strings.Contains(err.Error(), `端口占用冲突`) || !strings.Contains(err.Error(), `21/tcp`) {
		t.Fatalf("应在创建任务前拦截端口冲突，实际 err=%v", err)
	}
}

// TestBuildInstallPlanReportsPortConflict 安装计划应把端口冲突写入告警与
// PortConflicts 字段（前端预览展示、安装任务据此中止）。
func TestBuildInstallPlanReportsPortConflict(t *testing.T) {
	t.Setenv(`DOCKER_HOST`, `unix:///var/run/docker.sock`)
	stubVersionTags(t, nil, errTestVersionTags{})
	stubStorePortProbe(t, map[string]bool{`tcp/8080`: true}, `other-app`, false)
	spec := `
schema  = "gopanel.store/v1"
ident   = "demo"
name    = "Demo"
compose = '''
services:
  app:
    image: demo
    ports:
      - "8080:80"
'''
[[ports]]
host      = "8080"
container = "80"
`
	app := &storedata.App{Ident: `demo`, Name: `Demo`, RepoKey: `local`, Version: `1.0.0`, Spec: spec}
	plan, err := (&StoreService{}).BuildInstallPlan(app, &StoreApplyRequest{Ident: `demo`})
	if err != nil {
		t.Fatalf("生成安装计划失败: %v", err)
	}
	if len(plan.PortConflicts) != 1 || !strings.Contains(plan.PortConflicts[0], `8080/tcp`) {
		t.Fatalf("计划应包含端口冲突: %+v", plan.PortConflicts)
	}
	found := false
	for _, warning := range plan.Warnings {
		if strings.Contains(warning, `请修改安装端口`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("端口冲突应进入安装告警: %+v", plan.Warnings)
	}
}
