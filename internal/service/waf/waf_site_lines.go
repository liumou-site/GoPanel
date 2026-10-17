// waf_site_lines.go 站点级 coraza 指令生成（供 configsync 渲染注入）。
//
// 指令落在 nginx 系 server 块内（四层代理 stream 不适用，configsync 侧跳过）：
//   - 全局关闭 / 站点显式关闭 → coraza off（引擎加载时强制放行）；
//   - 启用 → coraza on + coraza_rules_file（全局规则文件，含 CRS / 自定义）；
//   - 站点模式与全局不一致时追加 coraza_rules 覆盖 SecRuleEngine。
//
// 查询失败静默返回空串（不因 WAF 查询错误阻塞站点渲染）。
package waf

import (
	"fmt"
	"path/filepath"
	"strings"

	wafdata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/waf"
	wafrepo "cnb.cool/liumou_site/Panel/GoPanel/internal/repository/waf"
)

// SiteServerLines 生成站点级 coraza 指令文本（含缩进与换行，空串表示不注入）。
// 引擎未安装时返回空串：coraza 指令在未加载模块的 nginx 上会报 unknown
// directive，必须先安装引擎再注入，避免破坏现有站点配置。
func (s *Service) SiteServerLines(siteUuid, indent string) string {
	if installed, _, _ := s.DetectEngine(); !installed {
		return ``
	}
	setting, err := s.GetSettings()
	if err != nil {
		return ``
	}
	if setting.Enabled != wafdata.FlagOn {
		return indent + `coraza off;` + "\n"
	}
	rule, err := wafrepo.New().GetSiteRule(siteUuid)
	if err == nil && rule != nil && rule.Enabled == wafdata.FlagOff {
		return indent + `coraza off;` + "\n"
	}
	abs, aerr := filepath.Abs(globalConfPath())
	if aerr != nil {
		abs = globalConfPath()
	}
	var sb strings.Builder
	sb.WriteString(indent + `coraza on;` + "\n")
	fmt.Fprintf(&sb, "%scoraza_rules_file %s;\n", indent, abs)
	mode := setting.Mode
	if rule != nil && strings.TrimSpace(rule.Mode) != `` {
		mode = strings.TrimSpace(rule.Mode)
	}
	if mode != setting.Mode {
		engine := `On`
		if mode == wafdata.ModeDetect {
			engine = `DetectionOnly`
		}
		fmt.Fprintf(&sb, "%scoraza_rules 'SecRuleEngine %s';\n", indent, engine)
	}
	return sb.String()
}
