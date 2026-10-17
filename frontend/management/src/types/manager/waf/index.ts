/** WAF 管理类型：全局设置 / 自定义规则 / 站点级设置 / 审计日志 */

/** 全局设置（下行） */
export interface WafSettings {
  /** 全局开关 on/off */
  enabled: string;
  /** 模式 detect / block */
  mode: string;
  /** OWASP CRS 规则集开关 on/off */
  crs_enabled: string;
  /** 审计日志开关 on/off */
  audit_enabled: string;
  /** 请求体检查 on/off */
  request_body_access: string;
}

/** 全局设置保存（上行） */
export interface WafSettingsSave {
  enabled?: string;
  mode?: string;
  crs_enabled?: string;
  audit_enabled?: string;
  request_body_access?: string;
}

/** 引擎与规则集状态总览 */
export interface WafStatus {
  /** coraza-nginx 引擎是否已安装 */
  engine_installed: boolean;
  /** 引擎版本 */
  module_version: string;
  /** 关联 Web 服务类型（nginx / openresty） */
  server_kind: string;
  /** 生效形态 native / docker（未检测到为空） */
  run_mode: string;
  /** 容器名（docker 形态；native 为空） */
  container: string;
  /** OWASP CRS 是否已下载 */
  crs_installed: boolean;
  /** CRS 版本 */
  crs_version: string;
  /** 自定义规则条数 */
  custom_rule_count: number;
  /** 审计日志文件数 */
  log_count: number;
}

/** 自定义规则条目 */
export interface WafCustomRuleItem {
  id: number;
  /** 规则名称 */
  name: string;
  /** 完整规则内容（编辑回显） */
  rule: string;
  /** 是否启用 on/off */
  enabled: string;
  /** 备注 */
  remark: string;
  /** 更新时间（Unix 秒） */
  updated: number;
  /** 规则内容截断预览 */
  preview: string;
}

/** 自定义规则保存（上行） */
export interface WafCustomRuleSave {
  name: string;
  /** SecLang 规则内容（SecRule/SecAction） */
  rule: string;
  enabled?: string;
  remark?: string;
}

/** 站点级 WAF 状态 */
export interface WafSiteItem {
  /** 站点 uuid */
  site_uuid: string;
  /** 站点名称 */
  site_name: string;
  /** 站点类型 */
  site_type: string;
  /** 域名 */
  domain: string;
  /** 监听端口 */
  listen_port: number;
  /** WAF 开关（未绑定=off） */
  enabled: string;
  /** 模式（未绑定取全局） */
  mode: string;
}

/** 站点级设置保存（上行） */
export interface WafSiteSave {
  enabled: string;
  mode: string;
}

/** 审计日志条目 */
export interface WafLogItem {
  /** 事务 ID */
  id: string;
  /** 请求时间 */
  time: string;
  /** 客户端 IP */
  client_ip: string;
  /** 请求方法 */
  method: string;
  /** 请求路径 */
  uri: string;
  /** 响应状态码 */
  status: string;
  /** 命中的规则消息 */
  messages: string[];
  /** 处置动作 blocked / detected */
  action: string;
}

/** 操作结果（引擎安装输出 / 应用消息） */
export interface WafActionResult {
  output?: string;
  message?: string;
}
