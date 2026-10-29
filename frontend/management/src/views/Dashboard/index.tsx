/**
 * 管理中心首页：资源统计卡片 + 主机面板 + 欢迎信息
 *
 * 统计卡片点击即跳转到对应资源页面（配置见 StatCards.tsx）；Docker 容器 / 镜像、
 * 已安装应用等分标签页的页面通过 `?tab=` 直达具体标签页。
 */
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Card, Col, Row, Space, Typography } from "antd";
import { CloudDownloadOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import StatCard from "@/components/StatCard";
import { getDashboard } from "@/api";
import type { DashboardData } from "@/types/dashboard/response";
import { reportError } from "@/utils/error";
import CheckCard from "./CheckCard";
import VersionInfo from "./VersionInfo";
import LicenseInfo from "./LicenseInfo";
import HostPanel from "./host/HostPanel";
import UpgradeModal from "./UpgradeModal";
import { buildStatCards } from "./StatCards";

export default function DashboardIndex() {
  const navigate = useNavigate();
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
      {/* 体检总分卡片：把「这台（和它管的那些）机器健康到什么程度」放到首屏，
          与下面的实时性能面板一起构成「一眼看健康」的区域 */}
      <div style={{ marginTop: 16 }}>
        <CheckCard />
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
