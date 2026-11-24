/**
 * 首页「体检总分 + 网络」并排一行。
 *
 * 左侧体检卡、右侧网络卡，两卡等高（Card height 100%）；lg 以下自动堆叠为
 * 上下两行。网络卡的数据来自 HostDataProvider，与下方宿主资源面板共用
 * 同一条指标流连接，不额外开 WS。
 */
import { Col, Row } from "antd";
import CheckCard from "./CheckCard";
import NetworkCard from "./host/NetworkCard";
import { useHostData } from "./host/HostDataContext";

export default function HostHealthRow() {
  const { env, metrics, loading, streaming } = useHostData();

  return (
    <Row gutter={[16, 16]} align="stretch">
      <Col xs={24} lg={10}>
        <CheckCard />
      </Col>
      <Col xs={24} lg={14}>
        <NetworkCard
          env={env}
          metrics={metrics}
          loading={loading}
          streaming={streaming}
        />
      </Col>
    </Row>
  );
}
