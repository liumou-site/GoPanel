/**
 * 管理中心首页：资源统计卡片 + 主机面板 + 欢迎信息
 *
 * 统计卡片点击即跳转到对应资源页面（配置见 StatCards.tsx）；Docker 容器 / 镜像、
 * 已安装应用等分标签页的页面通过 `?tab=` 直达具体标签页。
 */
import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Card, Col, Row, Space, Typography } from "antd";
import { CloudDownloadOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import StatCard from "@/components/StatCard";
import { useNode } from "@/context/NodeContext";
import {
  getAboutInfo,
  getDashboard,
  getDashboardSummary,
  toDashboardData,
} from "@/api";
import type {
  DashboardData,
  DashboardSummary,
} from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import HostHealthRow from "./HostHealthRow";
import VersionInfo from "./VersionInfo";
import LicenseInfo from "./LicenseInfo";
import HostPanel from "./host/HostPanel";
import { HostDataProvider } from "./host/HostDataContext";
import UpgradeModal from "./UpgradeModal";
import { buildStatCards } from "./StatCards";
import { mergeDashboardSummaries } from "./summaryMerge";

export default function DashboardIndex() {
  const navigate = useNavigate();
  const { nodes, isAll } = useNode();
  // 只合计在线节点：离线节点必然超时，等它只会拖慢首页（与节点探测口径一致）
  const onlineNodes = useMemo(
    () => nodes.filter((node) => node.status === "online"),
    [nodes],
  );
  const [data, setData] = useState<DashboardData | null>(null);
  const [loading, setLoading] = useState(true);
  const [upgradeOpen, setUpgradeOpen] = useState(false);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    const load = async () => {
      try {
        // 单节点 / 本机：直接读所选节点自己的统计（拦截器已按当前节点改写 URL）
        if (!isAll || onlineNodes.length === 0) {
          const local = await getDashboard();
          if (alive) setData(local);
          return;
        }
        // 综合视图：本机 + 各在线节点并行取统计后累加；单节点失败只丢弃它自己
        const [local, about, ...remotes] = await Promise.all([
          getDashboardSummary(),
          getAboutInfo(),
          ...onlineNodes.map((node) =>
            getDashboardSummary(node.uuid).catch(() => null),
          ),
        ]);
        if (!alive) return;
        const reachable = remotes.filter(
          (item): item is DashboardSummary => item !== null,
        );
        setData(
          toDashboardData(
            mergeDashboardSummaries([local, ...reachable]),
            about,
          ),
        );
      } catch (err) {
        // 使用默认数据展示，错误详情输出到控制台
        reportError(err, "加载仪表盘数据");
      } finally {
        if (alive) setLoading(false);
      }
    };
    void load();
    return () => {
      alive = false;
    };
  }, [isAll, onlineNodes]);

  const cards = data?.summary ? buildStatCards(data.summary) : [];

  return (
    <div>
      <PageTitle title="管理中心首页" />
      {isAll && nodes.length > 0 && (
        <div className="dashboard-scope-hint">
          资源统计为<b>在线节点合计</b>（本机 + {onlineNodes.length} 台在线节点
          {nodes.length - onlineNodes.length > 0
            ? `，${nodes.length - onlineNodes.length} 台离线未计入`
            : ""}
          ）。
        </div>
      )}
      <div className="stat-row">
        {cards.map((card) => {
          const to = card.to;
          return (
            <StatCard
              key={card.title}
              title={card.title}
              value={card.value}
              icon={card.icon}
              color={card.color}
              suffix={card.suffix}
              sub={card.sub}
              hint={to ? `点击进入：${card.toLabel || card.title}` : undefined}
              onClick={to ? () => navigate(to) : undefined}
            />
          );
        })}
      </div>
      {/* 「一眼看健康」区域：体检总分与网络并排（共用一条指标流连接），
          下方是宿主资源的实时性能面板 */}
      <div style={{ marginTop: 16 }}>
        <HostDataProvider>
          <HostHealthRow />
          <div style={{ marginTop: 16 }}>
            <HostPanel />
          </div>
        </HostDataProvider>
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
