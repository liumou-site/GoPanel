/** 证书表单 ACME（云平台签发）分支字段：CA / 目录地址 / DNS 账号 / 邮箱 */

import { Alert, Form, Input, Select, Tag } from "antd";
import type { ACMECAItem } from "@/types/certificate/response";
import type { DNSAccountItem } from "@/types/dns/account/response";

interface CertificateAcmeFieldsProps {
  cas: ACMECAItem[]; /** 可选 CA 列表（必填） */
  accounts: DNSAccountItem[]; /** 可用 DNS 账号列表（必填） */
  ca: string; /** 当前选中的 CA 标识（必填） */
  onCAChange: (value: string) => void; /** CA 选择变更回调（必填） */
}

export default function CertificateAcmeFields({
  cas,
  accounts,
  ca,
  onCAChange,
}: CertificateAcmeFieldsProps) {
  const currentCA = cas.find((c) => c.value === ca);

  return (
    <>
      <Form.Item
        label="证书平台（CA）"
        name="ca"
        tooltip="面板不写死 CA：可选内置 CA，也可填自定义 ACME 目录地址，避免直连境外 CA 的网络问题"
      >
        <Select
          getPopupContainer={() => document.body}
          value={ca}
          onChange={onCAChange}
          options={cas.map((c) => ({ value: c.value, label: c.label }))}
        />
      </Form.Item>
      {ca === "custom" && (
        <Form.Item
          label="ACME 目录地址"
          name="ca_endpoint"
          rules={[{ required: true, message: "请填写 ACME 目录地址" }]}
          tooltip="云厂商托管 ACME 或自建/代理网关的目录地址，如 https://acme.example.com/directory"
        >
          <Input placeholder="https://your-acme-gateway/directory" />
        </Form.Item>
      )}
      <Form.Item
        label="云平台 DNS 账号"
        name="dns_account_uuid"
        rules={[{ required: true, message: "请选择 DNS-01 验证使用的账号" }]}
        tooltip="用该账号自动写入 _acme-challenge TXT 记录完成域名所有权验证"
      >
        <Select
          getPopupContainer={() => document.body}
          placeholder="选择已在 DNS 页配置的云平台账号"
          options={accounts.map((a) => ({
            value: a.uuid,
            label: `${a.name}（${a.provider_name}）`,
          }))}
          notFoundContent="暂无 DNS 账号，请先到 DNS 页配置"
        />
      </Form.Item>
      <Form.Item
        label="ACME 账号邮箱"
        name="acme_email"
        tooltip="可选，用于接收 CA 的到期提醒与告警"
      >
        <Input placeholder="admin@example.com（可选）" />
      </Form.Item>
      {currentCA?.desc && (
        <Alert type="info" showIcon message={currentCA.desc} />
      )}
      <div style={{ marginTop: 8 }}>
        <Tag color="blue">DNS-01 验证：无需 CA 回连本机端口，内网同样可用</Tag>
      </div>
    </>
  );
}
