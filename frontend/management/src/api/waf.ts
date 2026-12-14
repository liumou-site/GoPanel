/** WAF 管理 API，对应后端 /waf REST 路由 */

import { request } from "@/api/client";
import type { ListResult } from "@/types/common";
import type {
  WafActionResult,
  WafCustomRuleItem,
  WafCustomRuleSave,
  WafLogItem,
  WafSettings,
  WafSettingsSave,
  WafSiteItem,
  WafSiteSave,
  WafStatus,
} from "@/types/manager/waf";

/** 引擎与规则集状态总览 */
export function getWafStatus() {
  return request<WafStatus>({
    url: "/waf/status",
    method: "GET",
  });
}

/** 读取全局设置 */
export function getWafSettings() {
  return request<WafSettings>({
    url: "/waf/settings",
    method: "GET",
  });
}

/** 保存全局设置 */
export function saveWafSettings(data: WafSettingsSave) {
  return request<WafSettings>({
    url: "/waf/settings",
    method: "PUT",
    data,
  });
}

/** 应用配置：生成规则文件并重载 Web 服务 */
export function applyWaf() {
  return request<WafActionResult>({
    url: "/waf/apply",
    method: "POST",
  });
}

/** 创建 coraza-nginx 引擎安装后台任务（编译注入耗时可达数分钟，返回 task_id） */
export function installWafEngine() {
  return request<{ task_id: string }>({
    url: "/waf/engine/install",
    method: "POST",
  });
}

/** 创建 OWASP CRS 规则集安装后台任务（返回 task_id） */
export function installWafCrs() {
  return request<{ task_id: string }>({
    url: "/waf/crs/install",
    method: "POST",
  });
}

/** 自定义规则分页列表 */
export function getWafRules(params: {
  page?: number;
  size?: number;
  enabled?: string;
}) {
  return request<ListResult<WafCustomRuleItem>>({
    url: "/waf/rules",
    method: "GET",
    params,
  });
}

/** 新增自定义规则 */
export function createWafRule(data: WafCustomRuleSave) {
  return request<WafCustomRuleItem>({
    url: "/waf/rules",
    method: "POST",
    data,
  });
}

/** 更新自定义规则 */
export function updateWafRule(id: number, data: WafCustomRuleSave) {
  return request<WafCustomRuleItem>({
    url: `/waf/rules/${id}`,
    method: "PUT",
    data,
  });
}

/** 删除自定义规则 */
export function deleteWafRule(id: number) {
  return request<void>({
    url: `/waf/rules/${id}`,
    method: "DELETE",
  });
}

/** 站点级 WAF 列表 */
export function getWafSites() {
  return request<WafSiteItem[]>({
    url: "/waf/sites",
    method: "GET",
  });
}

/** 保存站点级 WAF 设置 */
export function saveWafSite(siteUuid: string, data: WafSiteSave) {
  return request<void>({
    url: `/waf/sites/${siteUuid}`,
    method: "PUT",
    data,
  });
}

/** 审计日志分页查询 */
export function getWafLogs(params: { page?: number; size?: number }) {
  return request<ListResult<WafLogItem>>({
    url: "/waf/logs",
    method: "GET",
    params,
  });
}
