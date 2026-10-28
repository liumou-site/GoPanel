/**
 * 端口详情里的「一键放行」按钮。
 *
 * 放行的前提是防火墙能管：无防火墙 / 未启用 / 实现不支持规则管理 / 权限不足时
 * 按钮置灰并说明原因（点下去只会得到一条错误提示，不如提前讲清楚）。
 * 已放行的端口不再给按钮，避免「看起来能点、点了什么都不做」。
 */
import { Button, Space, Tag, Tooltip } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import type { ListeningPort, PortFirewallStatus } from "@/types/port/response";

interface Props {
  /** 端口详情（必填） */
  detail: ListeningPort;
  /** 防火墙状态（列表接口带回；null 表示未探测到） */
  firewall: PortFirewallStatus | null;
  /** 是否正在放行（必填） */
  releasing: boolean;
  /** 点击放行（必填） */
  onRelease: () => void;
}

/** 不可放行的原因；空串表示可以放行 */
function blockReason(
  detail: ListeningPort,
  firewall: PortFirewallStatus | null,
): string {
  if (detail.firewall_ok) return "该端口已在防火墙放行";
  if (!firewall || !firewall.available) {
    return "当前环境未检测到可用的防火墙（firewalld / ufw / nftables / iptables）";
  }
  if (!firewall.supported) {
    return `当前防火墙（${firewall.backend}）不支持规则管理，请手动放行`;
  }
  // 未启用时规则仍可写入持久化配置，允许操作，由提示说明生效时机
  return "";
}

export default function PortDetailFooter({
  detail,
  firewall,
  releasing,
  onRelease,
}: Props) {
  const blocked = blockReason(detail, firewall);
  const disabled = Boolean(blocked);
  return (
    <Space size={8} wrap>
      <Tooltip
        title={disabled ? blocked : "在防火墙补一条入站放行规则（默认持久化）"}
      >
        <Button
          type="primary"
          size="small"
          icon={<SafetyCertificateOutlined />}
          loading={releasing}
          disabled={disabled}
          onClick={onRelease}
        >
          一键放行
        </Button>
      </Tooltip>
      {detail.firewall_ok && <Tag color="green">已在防火墙放行</Tag>}
      {firewall && !firewall.enabled && firewall.available && (
        <Tag color="default">防火墙未启用，放行的规则将在启用后生效</Tag>
      )}
    </Space>
  );
}
