// nginx_waf.go 站点级 WAF（coraza）指令注入。
//
// 在 nginx 系 server 块渲染出口统一注入站点级 coraza 指令（反向代理 /
// 静态网站 / 子网站 / 1Panel 布局主文件；四层代理 stream 块不适用，跳过）。
// 指令内容由 waf service 生成（全局开关 / 站点绑定 / 模式覆盖），查询失败
// 静默返回空串，不影响站点配置渲染。
package configsync

import (
	wafsvc "cnb.cool/liumou_site/Panel/GoPanel/internal/service/waf"
)

// renderWafServerLines 站点级 coraza 指令（缩进由调用方给定，如 "\t"）。
func (s *ConfigSyncService) renderWafServerLines(siteUuid, indent string) string {
	return wafsvc.New().SiteServerLines(siteUuid, indent)
}
