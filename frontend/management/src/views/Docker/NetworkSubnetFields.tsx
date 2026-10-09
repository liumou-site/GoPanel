/**
 * 创建网络的「子网 + 网关」成对字段：带默认值、自动推导与实时校验。
 *
 * 默认值按「开箱可用」取：IPv4 子网 `172.30.0.0/24`（24 位，够一段小网用）、
 * IPv6 子网 `fd00::/64`（ULA 私网段，不需要向运营商申请）。改子网时同步把网关
 * 改成新网段内第一个可用地址 —— 与 Docker 自己分配网关时的取法一致。
 *
 * 子网与网关都是「填错立刻标红」：子网必须是<地址>/<前缀>、位宽在族内且协议对得上；
 * 网关必须是同族地址并落在网段内。服务端按同一套口径复核，这里只是把错误提前。
 */
import { Form, Input } from "antd";
import { ipv4InCidr, ipv6InCidr } from "@/utils/netCidr";
import { detectFamily, isIPv4, isIPv6 } from "@/utils/netLiteral";
import {
  familySubnet,
  gatewayForSubnet,
  normalizeSubnet,
} from "@/utils/netSubnet";

type Family = "ipv4" | "ipv6";

export interface SubnetFieldProps {
  /** 协议：决定默认值、占位符与提示文案 */
  family: Family;
  /** 子网字段名（如 ipv4_subnet） */
  subnetName: string;
  /** 网关字段名（如 ipv4_gateway） */
  gatewayName: string;
}

const PLACEHOLDER: Record<Family, { subnet: string; gateway: string }> = {
  ipv4: { subnet: "172.30.0.0/24", gateway: "172.30.0.1" },
  ipv6: { subnet: "fd00::/64", gateway: "fd00::1" },
};

const LABEL: Record<Family, string> = { ipv4: "IPv4", ipv6: "IPv6" };

/** 子网校验：位宽可省略（按 24 / 64 位补全），补全后地址与协议都必须合法 */
export function subnetRule(family: Family) {
  const label = LABEL[family];
  return (_rule: unknown, value: string | undefined) => {
    const text = (value ?? "").trim();
    if (!text) return Promise.resolve();
    if (!normalizeSubnet(text)) {
      return Promise.reject(
        new Error("子网格式为 地址/前缀长度，例如 172.30.0.0/24"),
      );
    }
    if (detectFamily(text) !== family) {
      return Promise.reject(new Error(`请填写 ${label} 网段`));
    }
    return Promise.resolve();
  };
}

/**
 * 网关校验：同族地址，且落在子网网段内。
 *
 * `net` 由调用方传入**本字段所属协议**的归一化网段；子网尚未填好、或填的是另一种
 * 协议的网段时不报「不在网段内」—— 那种情况由子网那条规则给出更准确的提示。
 */
export function gatewayRule(family: Family, net: string | null) {
  const label = LABEL[family];
  const check = family === "ipv6" ? isIPv6 : isIPv4;
  const inCidr = family === "ipv6" ? ipv6InCidr : ipv4InCidr;
  return (_rule: unknown, value: string | undefined) => {
    const text = (value ?? "").trim();
    if (!text) return Promise.resolve();
    if (!check(text)) {
      return Promise.reject(new Error(`请输入合法的 ${label} 地址`));
    }
    if (!net) return Promise.resolve();
    return inCidr(text, net)
      ? Promise.resolve()
      : Promise.reject(new Error(`网关不在子网内：${net}`));
  };
}

/**
 * 子网 + 网关两栏。改子网时把网关一并改到新网段，两者始终指向同一个网络。
 */
export function SubnetFields({
  family,
  subnetName,
  gatewayName,
}: SubnetFieldProps) {
  const form = Form.useFormInstance();
  const subnet = Form.useWatch<string | undefined>(subnetName, form) ?? "";
  const net = familySubnet(subnet, family);
  const placeholders = PLACEHOLDER[family];

  /**
   * 归一化子网并同步网关。
   *
   * 归一化包含「补默认位宽」与「掩成网络地址」两步：`10.99.5.77` 会变成
   * `10.99.5.0/24`。子网与网关在同一批 `setFieldsValue` 里写入，避免校验拿到
   * 半新半旧的一对值。
   */
  const syncSubnet = (raw: string) => {
    const trimmed = raw.trim();
    if (!trimmed) return;
    const normalized = familySubnet(trimmed, family);
    if (!normalized) return;
    const patch: Record<string, string> = { [subnetName]: normalized };
    patch[gatewayName] = gatewayForSubnet(normalized) ?? "";
    form.setFieldsValue(patch);
  };

  return (
    <div className="docker-create-grid">
      <Form.Item
        name={subnetName}
        label={`${LABEL[family]} 子网`}
        extra={`已按 ${family === "ipv6" ? "64" : "24"} 位预填，可改为实际网段`}
        rules={[{ validator: subnetRule(family) }]}
      >
        <Input
          placeholder={placeholders.subnet}
          allowClear
          className="pm-mono"
          onChange={(e) => syncSubnet(e.target.value ?? "")}
        />
      </Form.Item>
      <Form.Item
        name={gatewayName}
        label={`${LABEL[family]} 网关`}
        extra="随子网填网段内第一个地址"
        dependencies={[subnetName]}
        rules={[{ validator: gatewayRule(family, net) }]}
      >
        <Input
          placeholder={placeholders.gateway}
          allowClear
          className="pm-mono"
        />
      </Form.Item>
    </div>
  );
}
