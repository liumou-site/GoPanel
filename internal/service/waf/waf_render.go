// waf_render.go WAF 规则文件渲染与 Web 服务重载。
//
// 渲染输出为 coraza（ModSecurity SecLang 语法）规则文件：
//   - 全局 waf.conf：引擎参数 + OWASP CRS（可配）+ 自定义规则 Include；
//   - custom.conf：自定义规则（落库条目按启用状态输出，禁用输出注释）。
//
// 站点级 coraza 指令由 configsync 渲染 server 块时注入（见
// internal/service/sysconfig/configsync/nginx_waf.go），不在本文件处理。
package waf

import (
	"fmt"
	"strings"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	"cnb.cool/liumou178/GoPanel/internal/service/gcsexec"
)

// errInvalid 设置取值非法。
type errInvalid string

// Error 实现 error。
func (e errInvalid) Error() string { return string(e) }

// RenderGlobalConf 渲染全局规则文件文本。
func (s *Service) RenderGlobalConf(p wafdata.RenderGlobalConfParams, wafRoot string) string {
	// wafRoot 为容器内逻辑根（docker 形态，约定 /waf）；空 = 原生形态沿用相对路径
	auditPath, crsPath, customPath := auditDir(), crsDir(), customConfPath()
	if strings.Compare(wafRoot, ``) != 0 {
		auditPath = wafRoot + `/audit`
		crsPath = wafRoot + `/crs`
		customPath = wafRoot + `/custom.conf`
	}
	var sb strings.Builder
	sb.WriteString("# GoPanel WAF 全局规则（coraza-nginx，由面板生成，请勿手改）\n")
	sb.WriteString("# 生效：规则文件 → nginx -t → reload；站点级开关见面板「WAF - 站点」\n")
	if strings.Compare(p.Enabled, wafdata.FlagOff) == 0 {
		sb.WriteString("# 全局 WAF 已关闭（引擎不注入，所有站点放行）\n")
		return sb.String()
	}
	if strings.Compare(p.Mode, wafdata.ModeBlock) == 0 {
		sb.WriteString("SecRuleEngine On\n")
	} else {
		sb.WriteString("SecRuleEngine DetectionOnly\n")
	}
	if strings.Compare(p.RequestBody, wafdata.FlagOn) == 0 {
		sb.WriteString("SecRequestBodyAccess On\n")
		sb.WriteString("SecRequestBodyLimit 131072\n")
	}
	if strings.Compare(p.AuditEnabled, wafdata.FlagOn) == 0 {
		sb.WriteString("SecAuditEngine RelevantOnly\n")
		sb.WriteString("SecAuditLogType Concurrent\n")
		fmt.Fprintf(&sb, "SecAuditLogStorageDir %s\n", auditPath)
		sb.WriteString("SecAuditLogParts ABCFHZ\n")
	}
	// 默认处置：检测模式下命中只记日志不拦截
	sb.WriteString("SecDefaultAction \"phase:2,log,auditlog,pass\"\n")
	// OWASP CRS（Include 支持文件与通配模式）
	if strings.Compare(p.CrsEnabled, wafdata.FlagOn) == 0 {
		crs := crsPath
		sb.WriteString("\n# ---- OWASP Core Rule Set ----\n")
		fmt.Fprintf(&sb, "Include %s/crs-setup.conf\n", crs)
		fmt.Fprintf(&sb, "Include %s/plugins/*-config.conf\n", crs)
		fmt.Fprintf(&sb, "Include %s/plugins/*-before.conf\n", crs)
		fmt.Fprintf(&sb, "Include %s/rules/*.conf\n", crs)
		fmt.Fprintf(&sb, "Include %s/plugins/*-after.conf\n", crs)
	}
	// 自定义规则
	fmt.Fprintf(&sb, "\n# ---- 自定义规则 ----\nInclude %s\n", customPath)
	return sb.String()
}

// RenderCustomConf 渲染自定义规则文件（禁用条目输出为注释，便于回溯）。
func RenderCustomConf(rules []wafdata.WafCustomRule) string {
	var sb strings.Builder
	sb.WriteString("# GoPanel WAF 自定义规则（面板生成，请勿手改）\n")
	if len(rules) == 0 {
		sb.WriteString("# （暂无自定义规则）\n")
		return sb.String()
	}
	for _, r := range rules {
		rule := strings.TrimSpace(r.Rule)
		if strings.Compare(rule, ``) == 0 {
			continue
		}
		if strings.Compare(r.Enabled, wafdata.FlagOn) == 0 {
			fmt.Fprintf(&sb, "# %s\n%s\n", commentOf(r.Name), rule)
		} else {
			fmt.Fprintf(&sb, "# %s（已禁用）\n# %s\n", commentOf(r.Name), strings.ReplaceAll(rule, "\n", "\n# "))
		}
	}
	return sb.String()
}

// commentOf 规则名注释行（防注入：换行折叠）。
func commentOf(name string) string {
	name = strings.ReplaceAll(name, "\n", ` `)
	name = strings.ReplaceAll(name, "\r", ` `)
	return strings.TrimSpace(name)
}

// ---- Web 服务操作 ----

// nginxBinary 探测 nginx 系服务二进制（nginx / openresty）。
func nginxBinary() string {
	for _, name := range []string{`nginx`, `openresty`} {
		if p := gcsexec.LookPath(name); strings.Compare(p, ``) != 0 {
			return p
		}
		for _, dir := range []string{`/usr/sbin`, `/usr/local/bin`, `/usr/local/sbin`, `/usr/sbin`} {
			if strings.Compare(gcsexec.LookPath(dir+`/`+name), ``) != 0 {
				return dir + `/` + name
			}
		}
	}
	return ``
}

// Reload 校验配置并重载 Web 服务（nginx -t 失败不触发重载）。
// kind 为 nginx / openresty（语法一致，共用二进制探测）。
func (s *Service) Reload(kind string) error {
	// 容器形态：容器内检查 + 重载（openresty 命令缺失回退 nginx，与
	// webserver 的容器分派同口径）。原生形态走下方本机链路。
	if strings.Compare(nginxBinary(), ``) == 0 {
		t := resolveEngineTarget()
		if t == nil {
			return errInvalid(`未检测到运行的 nginx/openresty 服务（原生或容器）`)
		}
		if !t.mounted() {
			return errInvalid(containerMountHint(t))
		}
		if err := containerCheck(t.container, t.kind); err != nil {
			return err
		}
		return containerReload(t.container, t.kind)
	}
	bin := nginxBinary()
	if strings.Compare(bin, ``) == 0 {
		return errInvalid(`未检测到 nginx/openresty 二进制`)
	}
	if res := gcsexec.Run(10, bin, `-t`); res.Err != nil {
		return fmt.Errorf(`nginx 配置校验失败：%s %s`, strings.TrimSpace(res.Output), res.Err)
	}
	// 优先 systemctl（native 服务），失败回退 nginx -s reload
	if res := gcsexec.Run(15, `systemctl`, `reload`, kind); res.Err == nil {
		return nil
	}
	if res := gcsexec.Run(15, bin, `-s`, `reload`); res.Err != nil {
		return fmt.Errorf(`nginx 重载失败：%s %s`, strings.TrimSpace(res.Output), res.Err)
	}
	return nil
}
