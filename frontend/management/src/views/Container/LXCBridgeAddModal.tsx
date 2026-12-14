/** 添加 LXC 网络：创建独立 Linux 桥 + DHCP + NAT，供容器创建时选择。 */
import { useEffect, useMemo, useState } from "react";
import { Alert, Form, Input, Modal, message } from "antd";
import { ensureLXCNetwork } from "@/api/lxc_network";
import type {
  LXCBridgeItem,
  LXCNetworkStatus,
} from "@/types/container/lxc_network";
import { reportError } from "@/utils/error";
import { addrInCidr } from "@/utils/netSubnet";
import { detectFamily, isIPv4, splitCidr } from "@/utils/netLiteral";

interface Props {
  open: boolean;
  bridges: LXCBridgeItem[];
  onCancel: () => void;
  onCreated: (status: LXCNetworkStatus) => void;
}

interface FormValues {
  bridge: string;
  gateway: string;
  dhcp_start: string;
  dhcp_end: string;
  nameserver: string;
}

/** 从现有 lxcbrN 推断下一个桥名；没有任何 lxcbr 时从 lxcbr0 开始。 */
function nextBridgeName(bridges: LXCBridgeItem[]) {
  let max = -1;
  for (const row of bridges) {
    const match = /^lxcbr(\d+)$/.exec(row.name);
    if (match) max = Math.max(max, Number(match[1]));
  }
  return `lxcbr${max + 1}`;
}

/** 选一个未被现有桥占用的 10.0.N.0/24，默认 N 从 3 开始。 */
function nextSubnet(bridges: LXCBridgeItem[]) {
  const used = new Set<string>();
  for (const row of bridges) {
    for (const cidr of row.ipv4) {
      const { addr } = splitCidr(cidr);
      if (isIPv4(addr)) used.add(addr.split(".").slice(0, 3).join("."));
    }
  }
  for (let n = 3; n < 255; n += 1) {
    const prefix = `10.0.${n}`;
    if (used.has(prefix)) continue;
    return {
      gateway: `${prefix}.1/24`,
      dhcpStart: `${prefix}.2`,
      dhcpEnd: `${prefix}.254`,
    };
  }
  return {
    gateway: "10.1.0.1/24",
    dhcpStart: "10.1.0.2",
    dhcpEnd: "10.1.0.254",
  };
}

function ipv4Number(value: string) {
  const parts = value.split(".").map(Number);
  if (parts.length !== 4 || parts.some((p) => !Number.isInteger(p))) return -1;
  return (
    ((parts[0] << 24) | (parts[1] << 16) | (parts[2] << 8) | parts[3]) >>> 0
  );
}

/** 新建网桥会触发浏览器的网络状态变化，进行中的请求可能被标为 Network Error。 */
function isNetworkTransportError(err: unknown) {
  if (typeof err !== "object" || err === null) return false;
  // 只有未拿到 HTTP 响应的传输层失败才值得重试；4xx/5xx 直接交给调用方。
  const e = err as { response?: unknown };
  return !e.response;
}

/** 网络状态切换期间重试幂等创建；后端已建好桥时会直接返回检查结果。 */
async function ensureNetworkAfterHostChange(
  payload: Parameters<typeof ensureLXCNetwork>[0],
) {
  let lastError: unknown;
  for (let i = 0; i < 4; i += 1) {
    try {
      return await ensureLXCNetwork(payload);
    } catch (err) {
      lastError = err;
      if (!isNetworkTransportError(err)) throw err;
      await new Promise((resolve) => setTimeout(resolve, 1500));
    }
  }
  throw lastError;
}

export default function LXCBridgeAddModal({
  open,
  bridges,
  onCancel,
  onCreated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);
  const defaults = useMemo(() => nextSubnet(bridges), [bridges]);

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue({
      bridge: nextBridgeName(bridges),
      gateway: defaults.gateway,
      dhcp_start: defaults.dhcpStart,
      dhcp_end: defaults.dhcpEnd,
      nameserver: "223.5.5.5",
    });
  }, [open, bridges, defaults, form]);

  const submit = async () => {
    const v = await form.validateFields();
    const gatewayIP = splitCidr(v.gateway).addr;
    if (
      !addrInCidr(v.dhcp_start, v.gateway) ||
      !addrInCidr(v.dhcp_end, v.gateway)
    ) {
      message.warning("DHCP 起止地址必须落在网关所在网段内");
      return;
    }
    if (ipv4Number(v.dhcp_start) > ipv4Number(v.dhcp_end)) {
      message.warning("DHCP 起始地址不能大于结束地址");
      return;
    }
    if (v.dhcp_start === gatewayIP || v.dhcp_end === gatewayIP) {
      message.warning("DHCP 地址池不能包含桥网关地址");
      return;
    }
    setSubmitting(true);
    try {
      const status = await ensureNetworkAfterHostChange({
        bridge: v.bridge.trim(),
        gateway: v.gateway.trim(),
        dhcp_start: v.dhcp_start.trim(),
        dhcp_end: v.dhcp_end.trim(),
        nameserver: v.nameserver.trim(),
      });
      if (status.ready) {
        message.success(`LXC 网络 ${status.bridge} 已创建并可用`);
      } else {
        message.warning(
          `LXC 网络 ${status.bridge} 已创建，但仍有未就绪项：${(
            status.issues ?? []
          ).join("；")}`,
        );
      }
      onCreated(status);
      onCancel();
    } catch (err) {
      message.error(reportError(err, "添加 LXC 网络失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="添加 LXC 网络"
      open={open}
      width={600}
      okText="创建网络"
      cancelText="取消"
      confirmLoading={submitting}
      onOk={() => void submit()}
      onCancel={() => {
        if (!submitting) onCancel();
      }}
      mask={{ closable: false }}
      destroyOnHidden
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="创建独立 NAT 网桥"
        description="面板会创建 Linux 桥、启动专属 DHCP（dnsmasq），并补齐 FORWARD 放行与 MASQUERADE。新网络不接物理网卡，容器可出站访问；创建完成后可在容器创建页选择该桥。"
      />
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          name="bridge"
          label="桥接口名"
          extra="最长 15 个字符，建议按 lxcbrN 规划；创建后不支持改名"
          rules={[
            { required: true, message: "请输入桥接口名" },
            {
              pattern: /^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$/,
              message:
                "字母数字开头，仅含字母数字、点、下划线、连字符，最长 15 字符",
            },
            {
              validator: (_, value: string) =>
                bridges.some((b) => b.name === value)
                  ? Promise.reject(
                      new Error("宿主机已存在同名桥接口，请换一个名称"),
                    )
                  : Promise.resolve(),
            },
          ]}
        >
          <Input placeholder="lxcbr1" maxLength={15} allowClear />
        </Form.Item>
        <Form.Item
          name="gateway"
          label="桥网关（IPv4 CIDR）"
          extra="例如 10.0.4.1/24；同一宿主机内不能与现有桥网段重叠"
          rules={[
            { required: true, message: "请输入网关地址" },
            {
              validator: (_, value: string) => {
                const { addr, bits } = splitCidr(value ?? "");
                if (
                  detectFamily(addr) !== "ipv4" ||
                  bits === null ||
                  bits < 8
                ) {
                  return Promise.reject(
                    new Error("请输入带前缀的 IPv4 地址，如 10.0.4.1/24"),
                  );
                }
                return Promise.resolve();
              },
            },
          ]}
        >
          <Input placeholder="10.0.4.1/24" allowClear />
        </Form.Item>
        <div
          style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}
        >
          <Form.Item
            name="dhcp_start"
            label="DHCP 起始"
            rules={[
              { required: true, message: "请输入起始地址" },
              {
                validator: (_, value: string) =>
                  isIPv4(value)
                    ? Promise.resolve()
                    : Promise.reject(new Error("请输入合法 IPv4 地址")),
              },
            ]}
          >
            <Input placeholder="10.0.4.2" allowClear />
          </Form.Item>
          <Form.Item
            name="dhcp_end"
            label="DHCP 结束"
            rules={[
              { required: true, message: "请输入结束地址" },
              {
                validator: (_, value: string) =>
                  isIPv4(value)
                    ? Promise.resolve()
                    : Promise.reject(new Error("请输入合法 IPv4 地址")),
              },
            ]}
          >
            <Input placeholder="10.0.4.254" allowClear />
          </Form.Item>
        </div>
        <Form.Item
          name="nameserver"
          label="DHCP 下发 DNS"
          extra="多个地址用英文逗号分隔"
          rules={[{ required: true, message: "请输入 DNS 服务器" }]}
        >
          <Input placeholder="223.5.5.5,119.29.29.29" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
