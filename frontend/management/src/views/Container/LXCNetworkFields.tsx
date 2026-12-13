/** LXC 创建表单的网络分区：宿主网卡选择、DHCP / 静态 IP 与 VLAN。 */
import { useEffect, useState } from "react";
import { Alert, Col, Form, Input, InputNumber, Radio, Row, Select } from "antd";
import { getLXCNetworkInterfaces } from "@/api/lxc_network";
import type { LXCHostInterfaceItem } from "@/types/container/lxc_network";
import type { LXCPreflightResult } from "@/types/container/lxc_image";

/** 网络模式取值 */
export type NetMode = "dhcp" | "static" | "none";

/** 网络分区：选择 Linux 桥（veth）或物理网卡（macvlan）。 */
export function LXCNetworkFields({
  preflight,
}: {
  preflight: LXCPreflightResult | null;
}) {
  const form = Form.useFormInstance();
  const host = preflight?.host;
  const mode: NetMode = Form.useWatch("mode") ?? "dhcp";
  const bridge: string | undefined = Form.useWatch("bridge");
  // 宿主网卡列表：Linux 桥用于 veth，物理网卡用于 macvlan。
  // 读取失败时退回手动输入，并沿用默认桥的自动探测。
  const [interfaces, setInterfaces] = useState<LXCHostInterfaceItem[]>([]);
  useEffect(() => {
    let alive = true;
    let initTimer: ReturnType<typeof setTimeout> | undefined;
    getLXCNetworkInterfaces()
      .then((list) => {
        if (!alive) return;
        const sorted = [...list].sort((a, b) => {
          if (a.recommended !== b.recommended) return a.recommended ? -1 : 1;
          if (a.kind !== b.kind) return a.kind === "bridge" ? -1 : 1;
          return a.name.localeCompare(b.name);
        });
        setInterfaces(sorted);
        const preferred =
          sorted.find((i) => i.kind === "bridge" && i.recommended) ??
          sorted.find((i) => i.kind === "bridge");
        if (!preferred) return;
        // 等 Select 完成挂载后再写表单，避免 Form 尚未注册字段时丢值。
        initTimer = setTimeout(() => {
          if (!alive || form.getFieldValue("bridge")) return;
          form.setFieldsValue({ bridge: preferred.name, link_type: "veth" });
        }, 0);
      })
      .catch(() => setInterfaces([]));
    return () => {
      alive = false;
      if (initTimer) clearTimeout(initTimer);
    };
  }, [form]);

  const selectedKind = interfaces.find((i) => i.name === bridge)?.kind;
  const macvlan = selectedKind === "physical";
  useEffect(() => {
    form.setFieldValue("link_type", macvlan ? "macvlan" : "veth");
    if (macvlan) form.setFieldValue("vlan", 0);
  }, [form, macvlan]);

  const interfaceOptions = interfaces.map((item) => {
    const parts = [
      item.name,
      item.kind === "physical" ? "物理网卡" : "桥接口",
      item.ipv4?.[0] ?? "无地址",
    ];
    if (item.default_route) parts.push("默认路由");
    if (item.recommended) parts.push("推荐");
    return { value: item.name, label: parts.join(" · ") };
  });

  return (
    <>
      <Form.Item name="mode" label="网络模式" initialValue="dhcp">
        <Radio.Group
          optionType="button"
          buttonStyle="solid"
          options={[
            { label: "DHCP", value: "dhcp" },
            { label: "静态", value: "static" },
            { label: "不使用网络", value: "none" },
          ]}
        />
      </Form.Item>

      <Form.Item name="link_type" hidden initialValue="veth">
        <Input />
      </Form.Item>

      {mode !== "none" ? (
        <>
          {macvlan ? (
            <Alert
              type="warning"
              showIcon
              message="macvlan 直连：容器可访问局域网与外部网络，但不能直接访问宿主机本机 IP"
              style={{ marginBottom: 12 }}
            />
          ) : null}
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                name="bridge"
                label="网卡"
                tooltip={
                  macvlan
                    ? "物理网卡使用 macvlan 直连，容器会获得局域网地址"
                    : host?.bridge
                      ? `桥接口使用 veth 桥接；留空自动使用 ${host.bridge}`
                      : "桥接口使用 veth 桥接；留空自动探测或创建 lxcbr0"
                }
              >
                {interfaceOptions.length ? (
                  <Select
                    placeholder={host?.bridge ?? "自动选择 lxcbr0"}
                    options={interfaceOptions}
                    showSearch
                    optionFilterProp="label"
                    allowClear
                  />
                ) : (
                  <Input placeholder={host?.bridge ?? "lxcbr0"} allowClear />
                )}
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="vlan"
                label="VLAN ID"
                tooltip={
                  macvlan
                    ? "macvlan 直连不支持 VLAN ID"
                    : "0 或留空表示不打标签"
                }
              >
                <InputNumber
                  min={0}
                  max={4095}
                  disabled={macvlan}
                  style={{ width: "100%" }}
                  placeholder="0"
                />
              </Form.Item>
            </Col>
          </Row>
          {mode === "static" ? (
            <Row gutter={12}>
              <Col span={12}>
                <Form.Item
                  name="ip"
                  label="静态 IP（CIDR）"
                  tooltip="需包含子网掩码，例如 192.168.1.20/24"
                  rules={[{ required: true, message: "静态模式必须填写地址" }]}
                >
                  <Input placeholder="192.168.1.20/24" />
                </Form.Item>
              </Col>
              <Col span={12}>
                <Form.Item
                  name="gateway"
                  label="网关"
                  rules={[{ required: true, message: "静态模式必须填写网关" }]}
                >
                  <Input placeholder="192.168.1.1" />
                </Form.Item>
              </Col>
            </Row>
          ) : null}
        </>
      ) : null}
    </>
  );
}
