/** 端口监控统计卡片：监听数 / TCP / UDP / 暴露与放行情况 */

import { Card, Col, Row, Statistic } from "antd";
import type { PortListResult } from "@/types/port/response";
import { useStatusColors } from "@/hooks/useStatusColors";

interface PortSummaryProps {
  summary:
    PortListResult["summary"] | undefined; /** 端口统计汇总数据（必填） */
  loading: boolean; /** 加载中状态（必填） */
}

export default function PortSummary({ summary, loading }: PortSummaryProps) {
  const { successText, errorText } = useStatusColors();
  return (
    <Card size="small" className="pm-stat-card" loading={loading}>
      <Row gutter={16}>
        <Col span={4}>
          <Statistic title="监听端口" value={summary?.total ?? 0} />
        </Col>
        <Col span={4}>
          <Statistic title="TCP" value={summary?.tcp ?? 0} />
        </Col>
        <Col span={4}>
          <Statistic title="UDP" value={summary?.udp ?? 0} />
        </Col>
        <Col span={4}>
          <Statistic title="对外暴露" value={summary?.expose ?? 0} />
        </Col>
        <Col span={4}>
          <Statistic
            title="已放行"
            value={summary?.protected ?? 0}
            styles={{ content: { color: successText } }}
          />
        </Col>
        <Col span={4}>
          <Statistic
            title="暴露未放行"
            value={summary?.uncovered ?? 0}
            styles={{
              content: {
                color: (summary?.uncovered ?? 0) > 0 ? errorText : undefined,
              },
            }}
          />
        </Col>
      </Row>
    </Card>
  );
}
