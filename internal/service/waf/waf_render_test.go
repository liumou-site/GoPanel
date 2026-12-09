package waf

import (
	"strings"
	"testing"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
)

// TestRenderGlobalConfBlock 拦截模式 + CRS + 审计 + 请求体的完整渲染。
func TestRenderGlobalConfBlock(t *testing.T) {
	s := &Service{}
	out := normalizeSlashes(s.RenderGlobalConf(wafdata.RenderGlobalConfParams{
		Enabled: `on`, Mode: `block`, CrsEnabled: `on`, AuditEnabled: `on`, RequestBody: `on`,
	}, ``))
	for _, want := range []string{
		`SecRuleEngine On`,
		`SecRequestBodyAccess On`,
		`SecRequestBodyLimit 131072`,
		`SecAuditLogType Concurrent`,
		`SecAuditLogStorageDir data/waf/audit`,
		`Include data/waf/crs/crs-setup.conf`,
		`Include data/waf/crs/rules/*.conf`,
		`Include data/waf/custom.conf`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("渲染结果缺少 %q\n%s", want, out)
		}
	}
}

// normalizeSlashes 统一路径分隔符（Windows 上 filepath 输出反斜杠）。
func normalizeSlashes(s string) string {
	return strings.ReplaceAll(s, `\`, `/`)
}

// TestRenderGlobalConfDetect 检测模式引擎级别 DetectionOnly。
func TestRenderGlobalConfDetect(t *testing.T) {
	s := &Service{}
	out := s.RenderGlobalConf(wafdata.RenderGlobalConfParams{
		Enabled: `on`, Mode: `detect`, CrsEnabled: `off`, AuditEnabled: `off`, RequestBody: `off`,
	}, ``)
	if !strings.Contains(out, `SecRuleEngine DetectionOnly`) {
		t.Errorf("检测模式应输出 DetectionOnly\n%s", out)
	}
	if strings.Contains(out, `crs-setup`) {
		t.Errorf("CRS 关闭时不应 Include CRS\n%s", out)
	}
	if strings.Contains(out, `SecAuditLogType`) {
		t.Errorf("审计关闭时不应输出审计指令\n%s", out)
	}
}

// TestRenderGlobalConfOff 全局关闭只输出注释头（站点侧由 configsync 不注入）。
func TestRenderGlobalConfOff(t *testing.T) {
	s := &Service{}
	out := s.RenderGlobalConf(wafdata.RenderGlobalConfParams{
		Enabled: `off`, Mode: `detect`, CrsEnabled: `on`, AuditEnabled: `on`, RequestBody: `on`,
	}, ``)
	if strings.Contains(out, `SecRuleEngine`) || strings.Contains(out, `Include`) {
		t.Errorf("全局关闭时不应输出引擎指令\n%s", out)
	}
}

// TestRenderCustomConf 启用条目原样输出、禁用条目注释化。
func TestRenderCustomConf(t *testing.T) {
	rules := []wafdata.WafCustomRule{
		{Name: `拦截XSS`, Rule: `SecRule ARGS "@rx <script" "id:10001,phase:2,deny"`, Enabled: `on`},
		{Name: `禁用规则`, Rule: `SecAction "id:10002,phase:1,pass"`, Enabled: `off`},
	}
	out := RenderCustomConf(rules)
	if !strings.Contains(out, `SecRule ARGS "@rx <script"`) {
		t.Errorf("启用规则应原样输出\n%s", out)
	}
	if !strings.Contains(out, `已禁用`) {
		t.Errorf("禁用规则应带注释标记\n%s", out)
	}
	if strings.Contains(out, "\nSecAction") {
		t.Errorf("禁用规则应注释化，不应出现未注释的原行\n%s", out)
	}
}

// TestParseAuditLog 解析 coraza（ModSecurity 并发格式）审计日志。
func TestParseAuditLog(t *testing.T) {
	content := `--1710000000000-123-abc-A--
GET /wp-login.php HTTP/1.1
--1710000000000-123-abc-B--
Host: example.com
X-Real-IP: 1.2.3.4
--1710000000000-123-abc-F--
HTTP/1.1 403 Forbidden
--1710000000000-123-abc-H--

--1710000000000-123-abc-K--
Message: Warning. Pattern match "(?i:attack)" [file "rules/REQUEST-942-APPLICATION-ATTACK-SQLI.conf"] [line "12"] [id "942100"] [msg "SQL Injection Attack Detected"]
Action: Intercepted (phase 2)
Stopwatch: 1 2
--1710000000000-123-abc-Z--

--1710000000000-999-xyz-A--
POST /api/login HTTP/1.1
--1710000000000-999-xyz-B--
Host: example.com
--1710000000000-999-xyz-F--
HTTP/1.1 200 OK
--1710000000000-999-xyz-H--

--1710000000000-999-xyz-K--
Message: Warning. Pattern match "test" [id "950100"] [msg "HTTP 协议违规"]
Action: Passed (phase 1)
--1710000000000-999-xyz-Z--
`
	items := parseAuditLog(content)
	if len(items) != 2 {
		t.Fatalf("应解析出 2 条事务，实际 %d", len(items))
	}
	first := items[0]
	if strings.Compare(first.Method, `GET`) != 0 || strings.Compare(first.Uri, `/wp-login.php`) != 0 {
		t.Errorf("请求行解析错误：%s %s", first.Method, first.Uri)
	}
	if strings.Compare(first.ClientIp, `1.2.3.4`) != 0 {
		t.Errorf("客户端 IP 解析错误：%q", first.ClientIp)
	}
	if strings.Compare(first.Status, `403`) != 0 {
		t.Errorf("响应状态解析错误：%q", first.Status)
	}
	if strings.Compare(first.Action, `blocked`) != 0 {
		t.Errorf("拦截动作应归一为 blocked，实际 %q", first.Action)
	}
	if len(first.Messages) != 1 || !strings.Contains(first.Messages[0], `SQL Injection`) {
		t.Errorf("命中消息解析错误：%v", first.Messages)
	}
	if strings.Compare(items[1].Action, `detected`) != 0 {
		t.Errorf("Passed 动作应归一为 detected，实际 %q", items[1].Action)
	}
}
