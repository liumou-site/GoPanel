/** SSL 证书自动续签设置卡片 */
import { Alert, Button, Card, Form, Radio, Space, Switch, Tag } from "antd";
import { ClockCircleOutlined, SyncOutlined } from "@ant-design/icons";
import type {
  CertificateStatusInfo,
  RenewSettingsInfo,
} from "@/types/certificate/response";
import "./certificate.css";

interface Props {
  renew: RenewSettingsInfo | null; /** 自动续签设置信息（必填） */
  status: CertificateStatusInfo | null; /** 证书状态汇总（必填） */
  renewSaving: boolean; /** 保存设置中状态（必填） */
  checking: boolean; /** 正在检查续签状态（必填） */
  onSettings: (patch: {
    /** 更新续签设置回调（必填） */
    enabled?: boolean; /** 是否启用自动续签 */
    before_days?: number; /** 到期前几天触发续签 */
    retry_enabled?: boolean; /** 失败后是否重试 */
  }) => void;
  onCheck: () => void; /** 立即检查续签回调（必填） */
}

export default function RenewCard({
  renew,
  status,
  renewSaving,
  checking,
  onSettings,
  onCheck,
}: Props) {
  return (
    <Card
      size="small"
      style={{ marginBottom: 16 }}
      title={
        <Space>
          <ClockCircleOutlined />
          自动续签
          <Tag color={renew?.settings?.enabled ? "green" : "default"}>
            {renew?.settings?.enabled ? "已开启" : "已关闭"}
          </Tag>
          {renew?.settings?.before_days === 3
            ? null
            : renew?.settings?.retry_enabled && <Tag>7 天失败后 3 天重试</Tag>}
        </Space>
      }
      extra={
        <Space>
          <Button icon={<SyncOutlined />} loading={checking} onClick={onCheck}>
            立即检查
          </Button>
        </Space>
      }
    >
      <Form layout="inline" style={{ rowGap: 12 }}>
        <Form.Item label="续签节点">
          <Radio.Group
            value={renew?.settings?.before_days ?? 7}
            disabled={renewSaving}
            onChange={(e) => onSettings({ before_days: e.target.value })}
          >
            <Radio.Button value={7}>到期前 7 天</Radio.Button>
            <Radio.Button value={3}>到期前 3 天</Radio.Button>
          </Radio.Group>
        </Form.Item>
        <Form.Item label="启用">
          <Switch
            checked={renew?.settings?.enabled ?? true}
            loading={renewSaving}
            onChange={(v) => onSettings({ enabled: v })}
          />
        </Form.Item>
        {(renew?.settings?.before_days ?? 7) === 7 && (
          <Form.Item label="失败兜底重试">
            <Switch
              checked={renew?.settings?.retry_enabled ?? true}
              loading={renewSaving}
              onChange={(v) => onSettings({ retry_enabled: v })}
            />
          </Form.Item>
        )}
        <Form.Item label="检查周期">
          <Tag>{renew?.settings?.interval_minutes ?? 60} 分钟</Tag>
        </Form.Item>
        <Form.Item label="当前节点">
          <Tag color="blue">
            {status?.renew_node_label || renew?.label || "-"}
          </Tag>
        </Form.Item>
      </Form>
      <div className="cert-renew-nodes">
        {(status?.nodes || []).map((node) => (
          <Tag key={node.days} color={node.total > 0 ? "orange" : "default"}>
            剩余 ≤ {node.days} 天：{node.total} 张
          </Tag>
        ))}
        <span className="cert-renew-hint">
          仅云平台（ACME）证书参与自动续签；私有 CA
          证书请在列表中手动续期，手工导入证书不支持面板续期。
        </span>
      </div>
      {(status?.renew_failed ?? 0) > 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 12 }}
          message={`有 ${status?.renew_failed} 张证书上次续期失败，请检查网络或 DNS 账号凭据`}
        />
      )}
    </Card>
  );
}
