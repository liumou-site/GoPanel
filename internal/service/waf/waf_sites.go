// waf_sites.go 站点级 WAF 管理。
//
// 站点绑定表（waf_site_rule）以 reverse_proxy.uuid 为唯一键：未绑定 =
// 跟随全局（继承全局开关与模式）；绑定后可独立开关 / 覆盖模式。
// 站点级 coraza 指令由 configsync 渲染 server 块时注入（nginx_waf.go）。
package waf

import (
	"strings"

	wafdata "cnb.cool/liumou178/GoPanel/internal/model/waf"
	proxyrepo "cnb.cool/liumou178/GoPanel/internal/repository/proxy"
	wafrepo "cnb.cool/liumou178/GoPanel/internal/repository/waf"
)

// Sites 组装站点级 WAF 列表（全部反向代理站点 + 绑定状态）。
func (s *Service) Sites() ([]wafdata.WafSiteItem, error) {
	proxies, err := proxyrepo.New().ListAll()
	if err != nil {
		return nil, err
	}
	rules, err := wafrepo.New().ListSiteRules()
	if err != nil {
		return nil, err
	}
	ruleByUuid := map[string]*wafdata.WafSiteRule{}
	for i := range rules {
		ruleByUuid[rules[i].SiteUuid] = &rules[i]
	}
	items := make([]wafdata.WafSiteItem, 0, len(proxies))
	for _, p := range proxies {
		item := wafdata.WafSiteItem{
			SiteUuid:   p.Uuid,
			SiteName:   p.Name,
			SiteType:   p.Type,
			Domain:     p.Domain,
			ListenPort: p.ListenPort,
			Enabled:    wafdata.FlagOff,
			Mode:       wafdata.ModeDetect,
		}
		if rule, ok := ruleByUuid[p.Uuid]; ok {
			item.Enabled = orOff(rule.Enabled)
			item.Mode = orMode(rule.Mode)
		}
		items = append(items, item)
	}
	return items, nil
}

// SaveSite 保存站点级 WAF 设置（siteUuid 对应 reverse_proxy.uuid）。
func (s *Service) SaveSite(siteUuid string, in *wafdata.WafSiteSave) error {
	if strings.Compare(strings.TrimSpace(siteUuid), ``) == 0 {
		return errInvalid(`站点 uuid 不能为空`)
	}
	if in == nil {
		return errInvalid(`参数不能为空`)
	}
	if strings.Compare(in.Enabled, ``) != 0 && strings.Compare(in.Enabled, wafdata.FlagOn) != 0 && strings.Compare(in.Enabled, wafdata.FlagOff) != 0 {
		return errInvalid(`enabled 只接受 on / off`)
	}
	if strings.Compare(in.Mode, ``) != 0 && strings.Compare(in.Mode, wafdata.ModeDetect) != 0 && strings.Compare(in.Mode, wafdata.ModeBlock) != 0 {
		return errInvalid(`mode 只接受 detect / block`)
	}
	rule := &wafdata.WafSiteRule{
		SiteUuid: siteUuid,
		Enabled:  orOff(in.Enabled),
		Mode:     orMode(in.Mode),
	}
	return wafrepo.New().SaveSiteRule(rule)
}
