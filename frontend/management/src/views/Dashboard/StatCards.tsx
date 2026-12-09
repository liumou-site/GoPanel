/**
 * 首页资源统计卡片配置（从 index.tsx 拆出，控制主文件行数）
 *
 * 每张卡片都带 `to` 目标路由：点击卡片直接进入对应资源页面，
 * Docker / 应用商店这类分标签页的页面用 `?tab=` 直达具体标签页。
 */
import type { ReactNode } from "react";
import {
  ApiOutlined,
  ApartmentOutlined,
  AppstoreAddOutlined,
  AppstoreOutlined,
  CloudServerOutlined,
  ClusterOutlined,
  CodeSandboxOutlined,
  DatabaseOutlined,
  DesktopOutlined,
  DeploymentUnitOutlined,
  GlobalOutlined,
  KeyOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  SwapOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import type { DashboardSummary } from "@/types/dashboard/response";

/** 首页单张资源卡片 */
export interface StatCardItem {
  title: string; /** 卡片标题 */
  value: number | string; /** 统计数值（Docker 不可用时展示 "-"） */
  icon: ReactNode; /** 卡片图标 */
  color: string; /** 图标颜色 */
  suffix?: ReactNode; /** 数值后缀（容器卡片展示运行/总数） */
  sub?: ReactNode; /** 数值下方状态分布行（如「在线 5 · 离线 2」） */
  to?: string; /** 点击跳转的目标路由（可选，为空表示不可点击） */
  toLabel?: string; /** 跳转目标的展示名（悬停提示用） */
}

/** 状态分布片段（带色小字） */
const StatusPart = ({ text, color }: { text: string; color: string }) => (
  <span style={{ color }}>{text}</span>
);

/** 非零状态片段拼接（全零返回 undefined，不渲染 sub 行） */
function joinStatusParts(
  parts: { text: string; color: string; count: number }[],
): ReactNode {
  const active = parts.filter((p) => p.count > 0);
  if (active.length === 0) return undefined;
  return (
    <>
      {active.map((p, i) => (
        <span key={p.text}>
          {i > 0 && (
            <span style={{ color: "var(--text-3)", margin: "0 6px" }}>·</span>
          )}
          <StatusPart text={p.text} color={p.color} />
        </span>
      ))}
    </>
  );
}

/** 首页统计卡片：按面板实际业务资源渲染（主色走设计系统变量，明暗同值） */
export function buildStatCards(summary: DashboardSummary): StatCardItem[] {
  const dockerUp = summary.docker_available;
  // 未检测 = 总数 - 正常 - 异常（含 slow / unknown / 从未巡检）；clamp 防脏数据算出负数
  const aiUndetected = Math.max(
    0,
    summary.ai_accounts - summary.ai_accounts_ok - summary.ai_accounts_fail,
  );
  return [
    {
      title: "反向代理",
      value: summary.proxies,
      icon: <SwapOutlined />,
      color: "var(--accent)",
      to: "/manager/proxy",
      toLabel: "网站管理",
    },
    {
      title: "SSL 证书",
      value: summary.certificates,
      icon: <SafetyCertificateOutlined />,
      color: "var(--success)",
      to: "/manager/certificate",
      toLabel: "SSL 证书",
    },
    {
      title: "过期证书",
      value: summary.expired_certificates,
      icon: <WarningOutlined />,
      color: "var(--danger)",
      to: "/manager/certificate",
      toLabel: "SSL 证书（查看过期项）",
    },
    {
      title: "上游组",
      value: summary.upstreams,
      icon: <ClusterOutlined />,
      color: "var(--accent-2)",
      to: "/manager/upstream",
      toLabel: "上游管理",
    },
    {
      title: "后端节点",
      value: summary.backend_nodes,
      icon: <ApartmentOutlined />,
      color: "var(--accent-2)",
      to: "/manager/upstream",
      toLabel: "上游管理",
      sub: joinStatusParts([
        {
          text: `在线 ${summary.backend_nodes_online}`,
          color: "var(--success)",
          count: summary.backend_nodes_online,
        },
        {
          text: `离线 ${summary.backend_nodes_offline}`,
          color: "var(--danger)",
          count: summary.backend_nodes_offline,
        },
      ]),
    },
    {
      title: "数据库实例",
      value: summary.databases,
      icon: <DatabaseOutlined />,
      color: "var(--accent-3)",
      to: "/manager/database",
      toLabel: "数据库管理",
    },
    {
      title: "容器引擎",
      value: summary.container_engines,
      icon: <ApiOutlined />,
      color: "var(--success)",
      to: "/manager/container?tab=engine",
      toLabel: "容器管理 · 引擎",
      sub: joinStatusParts([
        {
          text: `可用 ${summary.container_engines_up}`,
          color: "var(--success)",
          count: summary.container_engines_up,
        },
        {
          text: `异常 ${summary.container_engines - summary.container_engines_up}`,
          color: "var(--danger)",
          count: summary.container_engines - summary.container_engines_up,
        },
      ]),
    },
    {
      title: "容器",
      value: dockerUp ? summary.docker_running : "-",
      suffix: dockerUp ? (
        <span style={{ fontSize: 14 }}>/ {summary.docker_containers}</span>
      ) : undefined,
      icon: <DeploymentUnitOutlined />,
      color: "var(--accent)",
      to: "/manager/container?tab=containers",
      toLabel: "容器管理 · 容器",
    },
    {
      title: "镜像",
      value: dockerUp ? summary.docker_images : "-",
      icon: <CodeSandboxOutlined />,
      color: "var(--accent-2)",
      to: "/manager/container?tab=images",
      toLabel: "容器管理 · 镜像",
    },
    {
      title: "主机节点",
      value: summary.host_nodes,
      icon: <DesktopOutlined />,
      color: "var(--warning)",
      to: "/manager/hostnodes",
      toLabel: "主机节点",
      // 节点数量之外补上在线/离线与待审批：首页一眼看出「有没有掉线 / 有没有人等在审批」
      sub: [
        `在线 ${summary.host_nodes_online}`,
        `离线 ${summary.host_nodes_offline}`,
        summary.host_node_applies > 0
          ? `待审批 ${summary.host_node_applies}`
          : "",
      ]
        .filter(Boolean)
        .join(" · "),
    },
    {
      title: "堡垒机主机",
      value: summary.ssh_hosts,
      icon: <CloudServerOutlined />,
      color: "var(--accent-3)",
      to: "/manager/bastion",
      toLabel: "堡垒机",
    },
    {
      title: "DNS 账号",
      value: summary.dns_accounts,
      icon: <GlobalOutlined />,
      color: "var(--warning)",
      to: "/manager/dns/accounts",
      toLabel: "DNS 账号",
      sub: joinStatusParts([
        {
          text: `正常 ${summary.dns_accounts_ok}`,
          color: "var(--success)",
          count: summary.dns_accounts_ok,
        },
        {
          text: `异常 ${summary.dns_accounts_fail}`,
          color: "var(--danger)",
          count: summary.dns_accounts_fail,
        },
        {
          text: `未检测 ${summary.dns_accounts - summary.dns_accounts_ok - summary.dns_accounts_fail}`,
          color: "var(--text-3)",
          count:
            summary.dns_accounts -
            summary.dns_accounts_ok -
            summary.dns_accounts_fail,
        },
      ]),
    },
    {
      title: "应用数据库",
      // 纳管实例里一共有多少个库（MySQL / PostgreSQL / MongoDB 合计），
      // 与「数据库实例」是两个口径：实例是机器，这里是实例里的库
      value: summary.app_databases,
      icon: <AppstoreAddOutlined />,
      color: "var(--accent-3)",
      to: "/manager/database",
      toLabel: "数据库管理",
    },
    {
      title: "已安装应用",
      value: summary.installed_apps,
      icon: <AppstoreOutlined />,
      color: "var(--success)",
      to: "/manager/store?tab=installed",
      toLabel: "应用商店 · 已安装",
    },
    {
      title: "AI 平台",
      value: summary.ai_platforms,
      icon: <RobotOutlined />,
      color: "var(--accent-2)",
      to: "/manager/ai-platforms",
      toLabel: "AI 平台",
    },
    {
      title: "AI 平台账户",
      value: summary.ai_accounts,
      icon: <KeyOutlined />,
      color: "var(--accent-3)",
      to: "/manager/ai-accounts",
      toLabel: "AI 平台账户",
      // 与 AI 账户页同一口径：ok=正常、failed=异常；其余（含 slow / 从未巡检）计入未检测
      sub: joinStatusParts([
        {
          text: `正常 ${summary.ai_accounts_ok}`,
          color: "var(--success)",
          count: summary.ai_accounts_ok,
        },
        {
          text: `异常 ${summary.ai_accounts_fail}`,
          color: "var(--danger)",
          count: summary.ai_accounts_fail,
        },
        {
          text: `未检测 ${aiUndetected}`,
          color: "var(--text-3)",
          count: aiUndetected,
        },
      ]),
    },
  ];
}
