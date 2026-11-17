/** SSL 证书概览统计卡片 */
import { Card, Col, Row, Statistic } from "antd";
import type { CertificateStatusInfo } from "@/types/certificate/response";

interface Props {
  status: CertificateStatusInfo | null; /** 证书状态汇总数据（必填，null 显示零值） */
}

export default function CertificateStats({ status }: Props) {
  return (
    <Row gutter={16} style={{ marginBottom: 16 }}>
      <Col span={4}>
        <Card size="small">
          <Statistic title="证书总数" value={status?.total ?? 0} />
        </Card>
      </Col>
      <Col span={4}>
        <Card size="small">
          <Statistic title="私有 CA 签发" value={status?.internal ?? 0} />
        </Card>
      </Col>
      <Col span={4}>
        <Card size="small">
          <Statistic title="云平台签发" value={status?.acme ?? 0} />
        </Card>
      </Col>
      <Col span={4}>
        <Card size="small">
          <Statistic
            title="30 天内到期"
            value={status?.expiring ?? 0}
            styles={{
              content: {
                color: status?.expiring ? "var(--warning)" : undefined,
              },
            }}
          />
        </Card>
      </Col>
      <Col span={4}>
        <Card size="small">
          <Statistic
            title="已过期"
            value={status?.expired ?? 0}
            styles={{
              content: {
                color: status?.expired ? "var(--danger)" : undefined,
              },
            }}
          />
        </Card>
      </Col>
      <Col span={4}>
        <Card size="small">
          <Statistic
            title="私有 CA"
            value={status?.ca_ready ? "已就绪" : "未生成"}
          />
        </Card>
      </Col>
    </Row>
  );
}
