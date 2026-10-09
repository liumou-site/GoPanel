/**
 * 创建容器弹窗的「网络 + 固定 IP」选择区。
 *
 * 网络从本机已有网络里挑（含面板 / 编排建出来的），选中后可给容器指定固定地址；
 * IPv4 校验在这里做轻量拦截（非法字面量 / 越界 / 驱动不支持 / 未选网络），
 * 服务端会按同一套口径复核。`NetworkCommandProps` 由父组件与本文件共用。
 */
import { Form, Input, Select } from "antd";
import type { DockerNetworkItem } from "@/types/docker/response";

/** 支持固定 IP 的网络驱动（与后端 containerNetworkDriversWithStaticIP 保持一致） */
const STATIC_IP_DRIVERS = ["bridge", "overlay"];

/** IPv4 字面量判定（四段 0-255，不校验网段归属） */
function isIPv4(value: string): boolean {
  const parts = value.trim().split(".");
  if (parts.length !== 4) return false;
  return parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255);
}

/** IPv4 是否落在 CIDR 子网内（客户端轻校验，服务端仍会复核） */
function ipv4InCidr(ip: string, cidr: string): boolean {
  const [net, bitsRaw] = cidr.trim().split("/");
  const bits = Number(bitsRaw);
  if (
    !isIPv4(ip) ||
    !isIPv4(net) ||
    !Number.isInteger(bits) ||
    bits < 0 ||
    bits > 32
  ) {
    return false;
  }
  const toInt = (v: string) =>
    v.split(".").reduce((acc, part) => (acc << 8) + Number(part), 0) >>> 0;
  // 32 位掩码在 JS 里需无符号右移，避免位移溢出
  const mask = bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
  return (toInt(ip) & mask) === (toInt(net) & mask);
}

export interface NetworkCommandProps {
  /** 本机 Docker 网络列表（供网络选择） */
  networks: DockerNetworkItem[];
}

export interface NetworkCommandProps {
  /** 本机 Docker 网络列表（供网络选择） */
  networks: DockerNetworkItem[];
}

/**
 * 网络选择 + 固定 IPv4。
 *
 * 「自定义网络」即从本机已有网络里挑一个（含面板/编排建出来的），选中后即可
 * 为该容器指定固定地址。固定 IP 只有自定义网络才有意义，因此未选网络时该字段
 * 禁用；所选驱动不支持固定 IP（host / none）时给出提示并禁用；填了地址但不在
 * 网络声明的任一子网内时即时拦下——服务端仍会复核，这里只是把错误提前。
 */
export function NetworkAndStaticIP({ networks }: NetworkCommandProps) {
  const form = Form.useFormInstance();
  const selected = Form.useWatch<string | undefined>("network", form);
  const current = networks.find((n) => n.name === selected);
  const subnets = current?.subnets ?? [];
  const driver = current?.driver ?? "";
  const driverSupportsIP =
    !driver || STATIC_IP_DRIVERS.includes(driver.toLowerCase());
  const disabled = !selected || !driverSupportsIP;

  let extra = "为容器在该网络内指定固定 IPv4（留空则由 Docker 动态分配）";
  if (!selected) {
    extra = "先选择自定义网络，再指定固定 IP";
  } else if (!driverSupportsIP) {
    extra = `网络驱动 ${driver} 不支持固定 IP（仅 bridge / overlay 支持）`;
  } else if (subnets.length === 0) {
    extra = "该网络未声明 IPAM 子网，无法固定 IP；请先为网络指定子网";
  } else {
    extra = `可用网段：${subnets.join("、")}`;
  }

  return (
    <div className="docker-create-grid">
      <Form.Item
        name="network"
        label="网络"
        extra="留空使用 Docker 默认 bridge"
      >
        <Select
          allowClear
          showSearch
          placeholder="默认 bridge"
          options={networks.map((n) => ({
            value: n.name,
            label: n.subnets?.length
              ? `${n.name}（${n.subnets.join("、")}）`
              : n.name,
          }))}
        />
      </Form.Item>
      <Form.Item
        name="static_ip"
        label="固定 IP"
        extra={extra}
        dependencies={["network"]}
        rules={[
          {
            validator: (_rule, value: string | undefined) => {
              if (!value) return Promise.resolve();
              if (!selected) {
                return Promise.reject(new Error("请先选择自定义网络"));
              }
              if (!isIPv4(value)) {
                return Promise.reject(new Error("请输入合法的 IPv4 地址"));
              }
              if (!driverSupportsIP) {
                return Promise.reject(
                  new Error(`网络驱动 ${driver} 不支持固定 IP`),
                );
              }
              if (subnets.length === 0) {
                return Promise.reject(
                  new Error("该网络未声明子网，无法固定 IP"),
                );
              }
              if (!subnets.some((cidr) => ipv4InCidr(value, cidr))) {
                return Promise.reject(
                  new Error(`地址不在网段内：${subnets.join("、")}`),
                );
              }
              return Promise.resolve();
            },
          },
        ]}
      >
        <Input
          placeholder="例如 172.20.0.9（留空自动分配）"
          disabled={disabled}
          allowClear
          className="pm-mono"
        />
      </Form.Item>
    </div>
  );
}
