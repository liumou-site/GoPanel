/** LXC 创建表单分区：基础信息、资源限额、网络、高级项（对齐 PVE pct create 字段）。 */
import { useEffect, useState } from "react";
import {
  Checkbox,
  Col,
  Collapse,
  Form,
  Input,
  InputNumber,
  Radio,
  Row,
  Select,
  Space,
} from "antd";
import { getLXCBridges } from "@/api/lxc_network";
import type { LXCPreflightResult } from "@/types/container/lxc_image";

/** 网络模式取值 */
export type NetMode = "dhcp" | "static" | "none";

/** 表单值与接口参数的映射由 LXCCreateModal 负责，本组件只渲染表单项。 */
export function LXCCreateFields({
  preflight,
}: {
  preflight: LXCPreflightResult | null;
}) {
  const host = preflight?.host;
  const mode: NetMode = Form.useWatch("mode") ?? "dhcp";
  // 宿主机桥接口列表：LXC 容器的网卡只能桥到已有桥上，直接给出可选项，
  // 避免手填拼写错误后创建失败（读取失败时退回手动输入）。
  const [bridges, setBridges] = useState<{ value: string; label: string }[]>(
    [],
  );
  useEffect(() => {
    let alive = true;
    getLXCBridges()
      .then((list) => {
        if (!alive) return;
        setBridges(
          list.map((b) => ({
            value: b.name,
            label:
              `${b.name}${b.ipv4?.[0] ? ` · ${b.ipv4[0]}` : ""}` +
              `${b.default_route ? "（默认路由）" : ""}`,
          })),
        );
      })
      .catch(() => setBridges([]));
    return () => {
      alive = false;
    };
  }, []);
  /** 选项值即桥名，标签附带地址与默认路由标记，便于选择 */
  const bridgeOptions = bridges;
  return (
    <>
      <Row gutter={12}>
        <Col span={12}>
          <Form.Item
            name="name"
            label="容器名"
            rules={[
              { required: true, message: "请填写容器名" },
              {
                pattern: /^[A-Za-z0-9._-]+$/,
                message: "仅字母数字、点、下划线、连字符",
              },
            ]}
          >
            <Input placeholder="例如 alpine-3-21" />
          </Form.Item>
        </Col>
        <Col span={12}>
          <Form.Item
            name="hostname"
            label="主机名"
            tooltip="写入 lxc.uts.name，留空则与容器名一致"
            rules={[
              {
                pattern: /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$|^$/,
                message: "小写字母/数字/连字符，1-63 位",
              },
            ]}
          >
            <Input placeholder="留空则同容器名" />
          </Form.Item>
        </Col>
      </Row>

      <Row gutter={12}>
        <Col span={8}>
          <Form.Item
            name="cores"
            label="CPU 核数"
            tooltip={`宿主机可用 ${host?.cpus ?? "?"} 核；0 表示不限制`}
          >
            <InputNumber
              min={0}
              max={host?.cpus ?? 256}
              step={2}
              style={{ width: "100%" }}
            />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item
            name="memory_mb"
            label="内存 (MB)"
            tooltip={`宿主机可用 ${host?.mem_avail_mb ?? "?"} MB，0 表示不限制`}
          >
            <InputNumber min={0} step={64} style={{ width: "100%" }} />
          </Form.Item>
        </Col>
        <Col span={8}>
          <Form.Item name="swap_mb" label="Swap (MB)" tooltip="0 表示不限制">
            <InputNumber min={0} step={64} style={{ width: "100%" }} />
          </Form.Item>
        </Col>
      </Row>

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

      {mode !== "none" ? (
        <>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item
                name="bridge"
                label="桥接口"
                tooltip={
                  host?.bridge
                    ? `宿主机探测到 ${host.bridge}，留空自动使用`
                    : "宿主机未探测到常见桥接口，请手动填写"
                }
              >
                {bridgeOptions.length ? (
                  <Select
                    placeholder={host?.bridge ?? "vmbr0"}
                    options={bridgeOptions}
                    showSearch
                    optionFilterProp="label"
                    allowClear
                  />
                ) : (
                  <Input placeholder={host?.bridge ?? "vmbr0"} allowClear />
                )}
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item
                name="vlan"
                label="VLAN ID"
                tooltip="0 或留空表示不打标签"
              >
                <InputNumber
                  min={0}
                  max={4095}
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
                  label="静态地址"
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

      <Collapse
        size="small"
        items={[
          {
            key: "advanced",
            label: "高级选项",
            children: (
              <>
                <Row gutter={12}>
                  <Col span={12}>
                    <Form.Item name="nameserver" label="DNS 服务器">
                      <Input placeholder="223.5.5.5" allowClear />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item name="search_domain" label="search 域">
                      <Input placeholder="lan" allowClear />
                    </Form.Item>
                  </Col>
                </Row>
                <Row gutter={12}>
                  <Col span={12}>
                    <Form.Item name="mtu" label="网卡 MTU">
                      <InputNumber
                        min={0}
                        style={{ width: "100%" }}
                        placeholder="沿用桥 MTU"
                      />
                    </Form.Item>
                  </Col>
                  <Col span={12}>
                    <Form.Item name="mac" label="MAC 地址">
                      <Input placeholder="留空自动生成" allowClear />
                    </Form.Item>
                  </Col>
                </Row>
                <Space size={24}>
                  <Form.Item
                    name="onboot"
                    valuePropName="checked"
                    style={{ marginBottom: 0 }}
                  >
                    <Checkbox>宿主机启动时自动启动</Checkbox>
                  </Form.Item>
                  <Form.Item
                    name="start"
                    valuePropName="checked"
                    style={{ marginBottom: 0 }}
                  >
                    <Checkbox>创建后立即启动</Checkbox>
                  </Form.Item>
                </Space>
              </>
            ),
          },
        ]}
      />
    </>
  );
}

/** 表单默认值：偶数资源，便于后续按 2 的倍数扩容。 */
export const LXCCreateDefaults = {
  cores: 2,
  memory_mb: 512,
  swap_mb: 512,
  mode: "dhcp" as NetMode,
  start: true,
  onboot: false,
  nameserver: "223.5.5.5",
  search_domain: "",
};
