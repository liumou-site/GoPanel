import type { ReactNode } from "react";

export interface MenuNode {
  path: string; /** 路由路径 */
  title: string; /** 菜单显示名称 */
  icon?: ReactNode; /** 菜单图标（可选） */
  children?: MenuNode[]; /** 子菜单列表（可选） */
}

/**
 * 侧边菜单（按功能模块归类）。
 *
 * 仅列出后端已实现的域，与 router/index.tsx 的路由一一对应；
 * 后端尚未迁移的功能不在此展示，避免死链。
 */
export const menuTree: MenuNode[] = [
  {
    path: "/dashboard",
    title: "仪表盘",
    children: [{ path: "/dashboard/index", title: "首页" }],
  },
  {
    path: "/website",
    title: "网站服务",
    children: [
      { path: "/manager/upstream", title: "上游管理" },
      { path: "/manager/proxy", title: "网站管理" },
      { path: "/manager/dns/accounts", title: "DNS 账号" },
      { path: "/manager/dns", title: "DNS 解析记录" },
      { path: "/manager/certificate", title: "SSL 证书" },
    ],
  },
  {
    path: "/apps",
    title: "应用管理",
    children: [
      { path: "/manager/store", title: "应用商店" },
      { path: "/manager/container", title: "容器管理" },
      { path: "/manager/database", title: "数据库管理" },
      { path: "/manager/backup", title: "备份中心" },
      { path: "/manager/file", title: "文件管理" },
    ],
  },
  {
    path: "/ai",
    title: "AI 平台",
    children: [
      { path: "/manager/ai-accounts", title: "平台账户" },
      { path: "/manager/ai-platforms", title: "平台管理" },
      { path: "/manager/ai-tools", title: "助手权限" },
    ],
  },
  {
    path: "/security",
    title: "安全防护",
    children: [
      { path: "/manager/safe_entry", title: "安全入口" },
      { path: "/manager/host_allowlist", title: "访问白名单" },
      { path: "/manager/cors", title: "跨域设置" },
      { path: "/manager/ip_whitelist", title: "IP 白名单" },
      { path: "/manager/ip_blacklist", title: "IP 黑名单" },
      { path: "/manager/firewall", title: "防火墙管理" },
      { path: "/manager/waf", title: "WAF 管理" },
      { path: "/manager/virus", title: "病毒扫描" },
    ],
  },
  {
    path: "/hosts",
    title: "主机管理",
    children: [
      { path: "/manager/hostnodes", title: "主机节点" },
      { path: "/manager/port", title: "端口监控" },
      { path: "/manager/system-check", title: "系统体检" },
      { path: "/manager/route", title: "路由管理" },
      { path: "/manager/services", title: "服务管理" },
      { path: "/manager/systemd", title: "systemd 服务" },
      { path: "/manager/cron", title: "定时任务" },
      { path: "/manager/ssh", title: "SSH 管理" },
      { path: "/manager/bastion", title: "堡垒机" },
      { path: "/manager/desktop", title: "远程桌面" },
    ],
  },
  {
    path: "/system",
    title: "系统管理",
    children: [
      { path: "/manager/operation-log", title: "操作日志" },
      { path: "/manager/tasks", title: "任务中心" },
      { path: "/manager/notify-center", title: "通知中心" },
      { path: "/manager/import-export", title: "导入导出" },
      { path: "/manager/settings", title: "系统设置" },
      { path: "/manager/automation", title: "自动化部署" },
      { path: "/manager/upgrade", title: "软件升级" },
      { path: "/manager/about", title: "关于系统" },
    ],
  },
];
