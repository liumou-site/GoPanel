import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Button, Card, Col, Row, Space, Typography } from "antd";
import {
  ApartmentOutlined,
  AppstoreOutlined,
  CloudDownloadOutlined,
  CloudServerOutlined,
  ClusterOutlined,
  CodeSandboxOutlined,
  DatabaseOutlined,
  DesktopOutlined,
  DeploymentUnitOutlined,
  GlobalOutlined,
  SafetyCertificateOutlined,
  SwapOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import StatCard from "@/components/StatCard";
import { getDashboard } from "@/api";
import type {
  DashboardData,
  DashboardSummary,
} from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import VersionInfo from "./VersionInfo";
import LicenseInfo from "./LicenseInfo";
import HostPanel from "./host/HostPanel";
import UpgradeModal from "./UpgradeModal";

interface StatCardItem {
  title: string; /** 卡片标题 */
  value: number | string; /** 统计数值（Docker 不可用时展示 "-"） */
  icon: ReactNode; /** 卡片图标 */
  color: string; /** 图标颜色 */
  suffix?: ReactNode; /** 数值后缀（容器卡片展示运行/总数） */
  sub?: ReactNode; /** 数值下方状态分布行（如「在线 5 · 离线 2」） */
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

/** 首页统计卡片：按面板实际业务资源渲染 */
function buildStatCards(summary: DashboardSummary): StatCardItem[] {
  const dockerUp = summary.docker_available;
  return [
    {
      title: "反向代理",
      value: summary.proxies,
      icon: <SwapOutlined />,
      color: "#1890ff",
    },
    {
      title: "SSL 证书",
      value: summary.certificates,
      icon: <SafetyCertificateOutlined />,
      color: "#52c41a",
    },
    {
      title: "过期证书",
      value: summary.expired_certificates,
      icon: <WarningOutlined />,
      color: "#ff4d4f",
    },
    {
      title: "上游组",
      value: summary.upstreams,
      icon: <ClusterOutlined />,
      color: "#722ed1",
    },
    {
      title: "后端节点",
      value: summary.backend_nodes,
      icon: <ApartmentOutlined />,
      color: "#9254de",
      sub: joinStatusParts([
        {
          text: `在线 ${summary.backend_nodes_online}`,
          color: "#52c41a",
          count: summary.backend_nodes_online,
        },
        {
          text: `离线 ${summary.backend_nodes_offline}`,
          color: "#ff4d4f",
          count: summary.backend_nodes_offline,
        },
      ]),
    },
    {
      title: "数据库实例",
      value: summary.databases,
      icon: <DatabaseOutlined />,
      color: "#2f54eb",
    },
    {
      title: "Docker 容器",
      value: dockerUp ? summary.docker_running : "-",
      suffix: dockerUp ? (
        <span style={{ fontSize: 14 }}>/ {summary.docker_containers}</span>
      ) : undefined,
      icon: <DeploymentUnitOutlined />,
      color: "#08979c",
    },
    {
      title: "Docker 镜像",
      value: dockerUp ? summary.docker_images : "-",
      icon: <CodeSandboxOutlined />,
      color: "#d48806",
    },
    {
      title: "主机节点",
      value: summary.host_nodes,
      icon: <DesktopOutlined />,
      color: "#fa8c16",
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
      color: "#13c2c2",
    },
    {
      title: "DNS 账号",
      value: summary.dns_accounts,
      icon: <GlobalOutlined />,
      color: "#eb2f96",
      sub: joinStatusParts([
        {
          text: `正常 ${summary.dns_accounts_ok}`,
          color: "#52c41a",
          count: summary.dns_accounts_ok,
        },
        {
          text: `异常 ${summary.dns_accounts_fail}`,
          color: "#ff4d4f",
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
      title: "已安装应用",
      value: summary.installed_apps,
      icon: <AppstoreOutlined />,
      color: "#00a5ef",
    },
  ];
}

export default function DashboardIndex() {
  const [data, setData] = useState<DashboardData | null>(null);
  const [loading, setLoading] = useState(true);
  const [upgradeOpen, setUpgradeOpen] = useState(false);

  useEffect(() => {
    getDashboard()
      .then(setData)
      .catch((e) => {
        // 使用默认数据展示，错误详情输出到控制台
        reportError(e, "加载仪表盘数据");
      })
      .finally(() => setLoading(false));
  }, []);

  const cards = data?.summary ? buildStatCards(data.summary) : [];

  return (
    <div>
      <PageTitle title="管理中心首页" />
      <div className="stat-row">
        {cards.map((card) => (
          <StatCard
            key={card.title}
            title={card.title}
            value={card.value}
            icon={card.icon}
            color={card.color}
          />
        ))}
      </div>
      <div style={{ marginTop: 16 }}>
        <HostPanel />
      </div>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={24}>
          <Card
            title="欢迎回来"
            loading={loading}
            extra={
              <Space size={8}>
                <Button
                  size="small"
                  icon={<CloudDownloadOutlined />}
                  onClick={() => setUpgradeOpen(true)}
                >
                  检查更新
                </Button>
              </Space>
            }
          >
            <Typography.Paragraph>
              欢迎使用 GoPanel 管理面板。
            </Typography.Paragraph>
            <Typography.Paragraph type="secondary">
              当前时间：{new Date().toLocaleString("zh-CN")}
            </Typography.Paragraph>
            <VersionInfo info={data?.buildInfo} />
            <LicenseInfo license={data?.license} />
          </Card>
        </Col>
      </Row>
      <UpgradeModal open={upgradeOpen} onClose={() => setUpgradeOpen(false)} />
    </div>
  );
}
