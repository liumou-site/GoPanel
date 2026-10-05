/** DNS 账号表单的证书签发渠道字段：渠道选择 + 自定义 ACME 目录 + 厂商自有通道提示。
 *
 * 从 DNSAccountForm 抽出的原因：与凭据字段同样是「按当前选择动态展开一组字段」，
 * 但归属另一主题（证书签发而非 DNS 凭据），且内含三处互斥分支，独立后表单主体更清爽。
 */
import { Alert, Form, Input, Select } from "antd";
import type { CertProviderItem } from "@/types/dns/account/response";

interface DNSAccountCertChannelProps {
  certProviders: CertProviderItem[]; /** 命中的可选证书渠道（空则不渲染） */
  certProvider: string; /** 当前选中的证书渠道 */
  onChange: (value: string) => void; /** 渠道变更回调（同步表单字段） */
}

export default function DNSAccountCertChannel({
  certProviders,
  certProvider,
  onChange,
}: DNSAccountCertChannelProps) {
  if (certProviders.length === 0) return null;

  return (
    <>
      <Form.Item
        label="证书签发渠道"
        name="cert_provider"
        tooltip="该账号用于证书签发时走的通道：云厂商自有接口由厂商完成校验与签发，网络更稳；ACME 标准协议则按证书上的 CA 目录签发"
      >
        <Select
          value={certProvider}
          onChange={(v) => onChange(v)}
          options={certProviders.map((p) => ({
            value: p.value,
            label: p.label,
          }))}
        />
      </Form.Item>
      {certProvider === "custom_acme" && (
        <Form.Item
          label="ACME 目录地址"
          name="cert_endpoint"
          tooltip="自建或代理 ACME 网关的目录地址，避免直连境外 CA"
        >
          <Input placeholder="https://your-acme-gateway/directory" />
        </Form.Item>
      )}
      {certProvider !== "acme" && certProvider !== "custom_acme" && (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 12 }}
          message="该账号将走厂商自有证书接口：由厂商后端完成域名校验与签发，不经公网 CA，国内网络下申请异常概率大幅降低"
        />
      )}
    </>
  );
}
