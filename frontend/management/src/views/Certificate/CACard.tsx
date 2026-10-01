/** 面板私有 CA 信息卡片 */
import { Button, Card, Descriptions, Space, Tooltip } from "antd";
import { DownloadOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import type { CertificateStatusInfo } from "@/types/certificate/response";
import { formatDateTime } from "@/utils/format";

interface Props {
  status: CertificateStatusInfo | null; /** 证书状态信息（必填，含 CA 就绪状态） */
  onDownload: () => void; /** 下载根证书回调（必填） */
}

export default function CACard({ status, onDownload }: Props) {
  return (
    <Card size="small" style={{ marginBottom: 16 }}>
      <Descriptions
        size="small"
        column={2}
        title={
          <Space>
            <SafetyCertificateOutlined />
            面板私有 CA
          </Space>
        }
        extra={
          <Button
            icon={<DownloadOutlined />}
            onClick={onDownload}
            disabled={!status?.ca_ready}
          >
            下载根证书
          </Button>
        }
      >
        <Descriptions.Item label="有效期至">
          {status?.ca_not_after
            ? formatDateTime(status.ca_not_after * 1000)
            : "-"}
        </Descriptions.Item>
        <Descriptions.Item label="用途说明">
          <Tooltip title="导入浏览器/操作系统信任区后，内网自签站点不再出现证书告警">
            <span>下载后导入信任区，内网站点直接受信任</span>
          </Tooltip>
        </Descriptions.Item>
      </Descriptions>
    </Card>
  );
}
