/** 证书表单云平台签发分支字段：云平台 / 认证账号 / 域名 / 签发通道（CA）/ 邮箱 */

import { useEffect, useMemo, useState } from "react";
import { Alert, Form, Input, Select, Tag } from "antd";
import type { ACMECAItem } from "@/types/certificate/response";
import type { DNSAccountItem } from "@/types/dns/account/response";
import CertificateDomainBuilder from "./CertificateDomainBuilder";
import { filterCAsForAccount } from "./certificateChannel";

interface CertificateAcmeFieldsProps {
  cas: ACMECAItem[]; /** 可选 CA 列表（必填） */
  accounts: DNSAccountItem[]; /** 可用 DNS 账号列表（必填） */
  ca: string; /** 当前选中的 CA 标识（必填） */
  accountUuid?: string; /** 当前选中的 DNS 账号（必填） */
  initialDomains?: string[]; /** 编辑证书时保留的既有域名（可选） */
  onCAChange: (value: string) => void; /** CA 选择变更回调（必填） */
  onAccountChange: (value: string) => void; /** DNS 账号选择变更回调（必填） */
}

export default function CertificateAcmeFields({
  cas,
  accounts,
  ca,
  accountUuid,
  initialDomains,
  onCAChange,
  onAccountChange,
}: CertificateAcmeFieldsProps) {
  // 平台由账号反推：同一平台可有多个认证账号，先选平台再收敛账号候选。
  const [platform, setPlatform] = useState<string>();
  const enabledAccounts = useMemo(
    () => accounts.filter((a) => a.enabled === "on"),
    [accounts],
  );
  const platforms = useMemo(() => {
    const seen = new Map<string, string>();
    for (const a of enabledAccounts) {
      if (!seen.has(a.provider))
        seen.set(a.provider, a.provider_name || a.provider);
    }
    return Array.from(seen, ([value, label]) => ({ value, label }));
  }, [enabledAccounts]);
  const platformAccounts = useMemo(
    () => accounts.filter((a) => a.provider === platform),
    [accounts, platform],
  );
  const enabledPlatformAccounts = useMemo(
    () => platformAccounts.filter((a) => a.enabled === "on"),
    [platformAccounts],
  );

  // 编辑既有证书时，从已保存账号反推平台，避免表单初始为空。
  useEffect(() => {
    if (!accountUuid) return;
    const account = accounts.find((a) => a.uuid === accountUuid);
    if (account && account.provider !== platform) setPlatform(account.provider);
  }, [accountUuid, accounts, platform]);

  // 只有一个平台时直接选中；多个平台时必须由用户先选，避免账号串台。
  useEffect(() => {
    if (platform || platforms.length !== 1) return;
    setPlatform(platforms[0].value);
  }, [platform, platforms]);

  // 平台下只有一个启用账号时默认选中并查询域名；多个账号时保留空值等用户选。
  useEffect(() => {
    if (!platform) return;
    if (
      accountUuid &&
      accounts.some((a) => a.uuid === accountUuid && a.provider === platform)
    ) {
      return;
    }
    if (enabledPlatformAccounts.length === 1) {
      onAccountChange(enabledPlatformAccounts[0].uuid);
    }
  }, [
    platform,
    accountUuid,
    accounts,
    enabledPlatformAccounts,
    onAccountChange,
  ]);

  const currentCA = cas.find((c) => c.value === ca);
  const account = accounts.find((a) => a.uuid === accountUuid);
  // 账号是「谁能用这条通道」的唯一依据：选了账号再收敛 CA 候选，
  // 官方 CA 始终可选，别家云厂商的通道不会出现
  const allowed = account
    ? filterCAsForAccount(cas, account.cert_provider)
    : cas;
  const platformEnabled = enabledPlatformAccounts.length > 0;

  /** 切平台时清空账号；新平台若只有一个账号会由上面的 effect 自动补选 */
  const handlePlatformChange = (value: string) => {
    setPlatform(value);
    onAccountChange("");
  };

  return (
    <>
      <Form.Item
        label="云平台"
        required
        tooltip="选择证书要使用的云平台；同一平台可以配置多个认证账号，域名候选由所选账号决定"
      >
        <Select
          getPopupContainer={() => document.body}
          placeholder="选择云平台"
          value={platform}
          onChange={handlePlatformChange}
          options={platforms}
          notFoundContent="暂无启用的云平台认证账号"
        />
      </Form.Item>
      {platforms.length === 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title="暂无启用的云平台认证账号"
          description="请先到「DNS 账号」页添加并启用账号，再回来签发证书。"
        />
      )}
      <Form.Item
        label="认证账号"
        name="dns_account_uuid"
        rules={[{ required: true, message: "请选择证书签发使用的认证账号" }]}
        tooltip="账号决定域名候选与签发凭据；同一平台有多个账号时需要先选定本次签发使用的账号"
      >
        <Select
          getPopupContainer={() => document.body}
          placeholder={platform ? "选择该平台的认证账号" : "请先选择云平台"}
          disabled={!platform}
          onChange={onAccountChange}
          options={platformAccounts.map((a) => ({
            value: a.uuid,
            label: a.enabled === "on" ? a.name : `${a.name}（已停用）`,
            disabled: a.enabled !== "on",
          }))}
          notFoundContent={platform ? "该平台暂无认证账号" : "请先选择云平台"}
        />
      </Form.Item>
      {platform && !platformEnabled && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title="该云平台下没有启用的认证账号"
          description="停用账号无法签发证书，请到「DNS 账号」页启用后再试。"
        />
      )}
      {accountUuid ? (
        <CertificateDomainBuilder
          accountUuid={accountUuid}
          initialDomains={initialDomains}
        />
      ) : (
        <Form.Item
          label="申请域名"
          tooltip="选择认证账号后，从该账号在云平台已有的域名中选择，并配置解析值"
        >
          <Select
            disabled
            getPopupContainer={() => document.body}
            placeholder="请先选择云平台和认证账号"
          />
        </Form.Item>
      )}
      {accountUuid && (
        <>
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
            <Alert type="info" showIcon title={currentCA.desc} />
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
      )}
    </>
  );
}
