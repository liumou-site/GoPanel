/** 证书表单云平台签发分支字段：签发通道（CA）/ 目录地址 / DNS 账号 / 邮箱 */

import { Alert, Form, Input, Select, Tag } from "antd";
import type { ACMECAItem } from "@/types/certificate/response";
import type { DNSAccountItem } from "@/types/dns/account/response";

interface CertificateAcmeFieldsProps {
  cas: ACMECAItem[]; /** 可选 CA 列表（必填） */
  accounts: DNSAccountItem[]; /** 可用 DNS 账号列表（必填） */
  ca: string; /** 当前选中的 CA 标识（必填） */
  accountUuid?: string; /** 当前选中的 DNS 账号（必填） */
  onCAChange: (value: string) => void; /** CA 选择变更回调（必填） */
  onAccountChange: (value: string) => void; /** DNS 账号选择变更回调（必填） */
}

export default function CertificateAcmeFields({
  cas,
  accounts,
  ca,
  accountUuid,
  onCAChange,
  onAccountChange,
}: CertificateAcmeFieldsProps) {
  const currentCA = cas.find((c) => c.value === ca);
  const account = accounts.find((a) => a.uuid === accountUuid);
  // 账号是「谁能用这条通道」的唯一依据：选了账号再收敛 CA 候选，
  // 官方 CA 始终可选，别家云厂商的通道不会出现
  const allowed = account
    ? cas.filter((c) => !c.provider || c.provider === account.cert_provider)
    : cas;

  return (
    <>
      <Form.Item
        label="云平台 DNS 账号"
        name="dns_account_uuid"
        rules={[{ required: true, message: "请选择证书签发使用的账号" }]}
        tooltip="账号决定签发通道与验证凭据：标准协议通道用它做 DNS-01 验证，云厂商通道用它调厂商自有证书接口"
      >
        <Select
          getPopupContainer={() => document.body}
          placeholder="选择已在 DNS 页配置的云平台账号"
          onChange={onAccountChange}
          options={accounts.map((a) => ({
            value: a.uuid,
            label: `${a.name}（${a.provider_name} · ${a.cert_provider_name}）`,
          }))}
          notFoundContent="暂无 DNS 账号，请先到 DNS 页配置"
        />
      </Form.Item>
      <Form.Item
        label="证书签发通道（CA）"
        name="ca"
        tooltip="官方 CA 走 ACME 标准协议，任何厂商账号都能用；云厂商通道只能用该厂商自己的账号，由厂商后端签发"
      >
        <Select
          getPopupContainer={() => document.body}
          value={ca}
          onChange={onCAChange}
          options={allowed.map((c) => ({
            value: c.value,
            label: c.provider ? `${c.label}（厂商自有接口）` : c.label,
          }))}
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
        {currentCA?.provider ? (
          <Tag color="green">
            云厂商自有接口：由厂商完成域名校验与签发，不经公网
            CA，国内网络下最稳
          </Tag>
        ) : (
          <Tag color="blue">
            ACME 标准协议：DNS-01 验证，无需回连本机端口，内网同样可用
          </Tag>
        )}
      </div>
    </>
  );
}
