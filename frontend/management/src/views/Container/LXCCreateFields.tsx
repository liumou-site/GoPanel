/** LXC 创建表单分区：基础信息、资源限额、网络、高级项（对齐 PVE pct create 字段）。 */
import {
  Checkbox,
  Col,
  Collapse,
  Form,
  Input,
  InputNumber,
  Row,
  Space,
  Typography,
} from "antd";
import type { LXCPreflightResult } from "@/types/container/lxc_image";
import { LXCNetworkFields, type NetMode } from "./LXCNetworkFields";
import { LXCBindFields } from "./LXCBindFields";

/** 表单值与接口参数的映射由 LXCCreateModal 负责，本组件只渲染表单项。 */
export function LXCCreateFields({
  preflight,
}: {
  preflight: LXCPreflightResult | null;
}) {
  const form = Form.useFormInstance();
  const onboot = Boolean(Form.useWatch("onboot", form));
  const host = preflight?.host;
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

      <Row gutter={12}>
        <Col span={8}>
          <Form.Item
            name="rootfs_size_gb"
            label="系统磁盘 (GB)"
            tooltip="以 ext4 镜像承载 rootfs 并施加硬性容量限制，容器写满后报磁盘满；默认 10 GB"
          >
            <InputNumber min={2} max={2048} style={{ width: "100%" }} />
          </Form.Item>
        </Col>
        <Col span={16}>
          <Form.Item
            name="disk_dir"
            label="宿主机存储目录"
            tooltip="系统磁盘与数据磁盘保存到该目录下的容器 ID 子目录；留空使用默认路径，可改为数据盘目录避免占满宿主机系统盘"
            extra={
              <span>
                当前默认容器磁盘保存路径：
                <Typography.Text copyable code>
                  {host?.default_disk_dir || "加载中..."}
                </Typography.Text>
              </span>
            }
          >
            <Input
              placeholder={
                host?.default_disk_dir || "留空使用默认容器磁盘保存路径"
              }
              allowClear
            />
          </Form.Item>
        </Col>
      </Row>

      <LXCNetworkFields preflight={preflight} />

      <LXCBindFields />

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
                <Row gutter={12}>
                  <Col span={12}>
                    <Form.Item
                      name="start_order"
                      label="启动顺序"
                      initialValue={LXCCreateDefaults.start_order}
                      tooltip="1-100，数字越小越先启动；仅开启开机自启时生效"
                    >
                      <InputNumber
                        min={1}
                        max={100}
                        disabled={!onboot}
                        style={{ width: "100%" }}
                      />
                    </Form.Item>
                  </Col>
                </Row>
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
  rootfs_size_gb: 10,
  disk_dir: "",
  mode: "dhcp" as NetMode,
  link_type: "veth",
  bridge: "",
  start: true,
  onboot: false,
  start_order: 100,
  nameserver: "223.5.5.5",
  search_domain: "",
  binds: [],
};
