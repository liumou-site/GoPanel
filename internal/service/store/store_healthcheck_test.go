// store_healthcheck_test.go 健康检查声明：解析规范化、编排注入与运行状态判定
package service

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestNormalizeStoreHealthChecks(t *testing.T) {
	raw := []healthCheckRaw{
		{Service: `backend`, Type: `http`, Port: int64(12389), Path: `/health`, StartPeriod: 90},
		{Service: `backend`, Type: `cmd`, Command: `echo hi`}, // 重复服务：丢弃
		{Service: `frontend`},                                // http 缺端口：丢弃
		{Service: `cron`, Type: `cmd`},                       // cmd 缺命令：丢弃
		{Service: `x`, Type: `grpc`},                         // 未知类型：丢弃
		{Service: `web`, Type: `HTTP`, Port: `${HTTP_PORT}`}, // 类型归一 + ${VAR} 端口保留
		{Service: `tcp`, Type: `http`, Port: int64(80), Interval: 5, Timeout: 2, Retries: 2},
	}
	got := normalizeStoreHealthChecks(raw)
	if len(got) != 3 {
		t.Fatalf("应保留 3 条有效声明，实际 %d: %+v", len(got), got)
	}
	backend := got[0]
	if strings.Compare(backend.Type, `http`) != 0 || strings.Compare(backend.Port, `12389`) != 0 || backend.Interval != storeHCDefaultInterval ||
		backend.Timeout != storeHCDefaultTimeout || backend.Retries != storeHCDefaultRetries || backend.StartPeriod != 90 {
		t.Errorf("backend 声明规范化不符: %+v", backend)
	}
	web := got[1]
	if strings.Compare(web.Type, `http`) != 0 || strings.Compare(web.Port, `${HTTP_PORT}`) != 0 {
		t.Errorf("web 声明应保留 ${VAR} 端口引用: %+v", web)
	}
	if got[2].Interval != 5 || got[2].Timeout != 2 || got[2].Retries != 2 {
		t.Errorf("自定义节奏未生效: %+v", got[2])
	}
}

func TestInjectStoreHealthChecks(t *testing.T) {
	compose := `
services:
  backend:
    image: server:1
    healthcheck:
      test: ["CMD", "true"]
  frontend:
    image: web:1
`
	hcs := []StoreHealthCheck{
		{Service: `backend`, Type: `http`, Port: `12389`},               // 模板自带：跳过
		{Service: `frontend`, Type: `http`, Port: `80`, Path: `health`}, // 注入
		{Service: `ghost`, Type: `cmd`, Command: `true`},                // 服务不存在：告警
	}
	out, warnings, err := injectStoreHealthChecks(compose, hcs)
	if err != nil {
		t.Fatalf("注入失败: %v", err)
	}
	if len(warnings) != 2 {
		t.Fatalf("应产生 2 条告警（模板自带 + 服务缺失），实际 %v", warnings)
	}
	var doc struct {
		Services map[string]struct {
			HealthCheck *struct {
				Test []string `yaml:"test"`
			} `yaml:"healthcheck"`
		} `yaml:"services"`
	}
	if err := yamlUnmarshalForTest(out, &doc); err != nil {
		t.Fatalf("注入结果 YAML 解析失败: %v", err)
	}
	if doc.Services[`backend`].HealthCheck == nil || strings.Compare(doc.Services[`backend`].HealthCheck.Test[1], `true`) != 0 {
		t.Errorf("模板自带 healthcheck 应原样保留，实际 %+v", doc.Services[`backend`].HealthCheck)
	}
	frontHC := doc.Services[`frontend`].HealthCheck
	if frontHC == nil || len(frontHC.Test) != 2 {
		t.Fatalf("frontend 应注入 healthcheck，实际 %+v", frontHC)
	}
	if !strings.Contains(frontHC.Test[1], `http://127.0.0.1:80/health`) {
		t.Errorf("探测命令应包含归一化后的 URL，实际 %q", frontHC.Test[1])
	}
}

func TestInjectStoreHealthChecksEmpty(t *testing.T) {
	out, warnings, err := injectStoreHealthChecks("services: {}\n", nil)
	if err != nil || len(warnings) != 0 || strings.Compare(out, "services: {}\n") != 0 {
		t.Fatalf("空声明应原样返回: %v %v %q", err, warnings, out)
	}
}

func TestStoreHealthCheckTestCommand(t *testing.T) {
	hc := StoreHealthCheck{Type: `http`, Port: `12389`, Timeout: 5}
	cmd, err := storeHealthCheckTest(hc)
	if err != nil {
		t.Fatalf("生成探测命令失败: %v", err)
	}
	if !strings.HasPrefix(cmd, `wget -q -O /dev/null -T 5 http://127.0.0.1:12389/health`) ||
		!strings.Contains(cmd, `curl -fsS -m 5 http://127.0.0.1:12389/health || exit 1`) {
		t.Errorf("探测命令形态不符: %q", cmd)
	}
	// 非数值端口（渲染遗漏）应报错
	if _, err := storeHealthCheckTest(StoreHealthCheck{Type: `http`, Port: `${PORT}`}); err == nil {
		t.Errorf("非数值端口应报错")
	}
	// path 缺前导斜杠时归一化
	cmd2, err := storeHealthCheckTest(StoreHealthCheck{Type: `http`, Port: `80`, Path: `ping`, Host: `backend`})
	if err != nil || !strings.Contains(cmd2, `http://backend:80/ping`) {
		t.Errorf("path/host 归一化不符: %q err=%v", cmd2, err)
	}
}

func TestParseStoreComposePsHealthStates(t *testing.T) {
	running := `{"Service":"backend","State":"running","Health":"healthy"}
{"Service":"frontend","State":"running","Health":"healthy"}`
	if state, _ := parseStoreComposePs(running); strings.Compare(state, `running`) != 0 {
		t.Errorf("全部 healthy 应为 running，实际 %s", state)
	}
	starting := `{"Service":"backend","State":"running","Health":"starting"}
{"Service":"frontend","State":"running"}`
	if state, _ := parseStoreComposePs(starting); strings.Compare(state, `starting`) != 0 {
		t.Errorf("存在 starting 应为 starting，实际 %s", state)
	}
	unhealthy := `{"Service":"backend","State":"running","Health":"unhealthy"}
{"Service":"frontend","State":"running","Health":"healthy"}`
	if state, _ := parseStoreComposePs(unhealthy); strings.Compare(state, `unhealthy`) != 0 {
		t.Errorf("存在 unhealthy 应为 unhealthy，实际 %s", state)
	}
	mixed := `{"Service":"backend","State":"running","Health":"healthy"}
{"Service":"frontend","State":"exited"}`
	if state, _ := parseStoreComposePs(mixed); strings.Compare(state, `running`) != 0 {
		t.Errorf("部分容器运行仍应 running，实际 %s", state)
	}
	if state, _ := parseStoreComposePs(``); strings.Compare(state, `stopped`) != 0 {
		t.Errorf("空输出应为 stopped，实际 %s", state)
	}
}

// yamlUnmarshalForTest 测试辅助
func yamlUnmarshalForTest(data string, out *struct {
	Services map[string]struct {
		HealthCheck *struct {
			Test []string `yaml:"test"`
		} `yaml:"healthcheck"`
	} `yaml:"services"`
}) error {
	return yaml.Unmarshal([]byte(data), out)
}
