/** 创建网络弹窗：名称 / 驱动 / IPv4 / IPv6 双栈子网 / 驱动选项 / 标签（ISSUE #93） */
import { useState } from "react";
import { Form, Input, Modal, Select, Switch, message } from "antd";
import { createDockerNetwork } from "@/api/docker_network";
import type { DockerNetworkCreateInput } from "@/types/docker/network";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onCreated: () => void; /** 创建成功回调（父组件刷新列表）（必填） */
}

interface FormValues {
  name: string;
  driver: string;
  internal: boolean;
  ipv4: boolean;
  ipv4_subnet?: string;
  ipv4_gateway?: string;
  ipv6: boolean;
  ipv6_subnet?: string;
  ipv6_gateway?: string;
  options_text?: string;
  labels_text?: string;
}

const DRIVER_OPTIONS = [
  { value: "bridge", label: "bridge（默认桥接）" },
  { value: "host", label: "host（宿主网络）" },
  { value: "none", label: "none（无网络）" },
  { value: "overlay", label: "overlay（集群覆盖）" },
  { value: "macvlan", label: "macvlan（物理网卡直连）" },
];

/** 每行一条 K=V 文本 → 键值对列表（忽略空行） */
function parseKVText(
  text: string | undefined,
): { key: string; value: string }[] {
  return (text ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const i = line.indexOf("=");
      return i < 0
        ? { key: line, value: "" }
        : { key: line.slice(0, i).trim(), value: line.slice(i + 1).trim() };
    });
}

export default function NetworkCreateModal({
  open,
  onCancel,
  onCreated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);
  const ipv4 = Form.useWatch("ipv4", form);
  const ipv6 = Form.useWatch("ipv6", form);

  const submit = async () => {
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      const input: DockerNetworkCreateInput = {
        name: v.name,
        driver: v.driver,
        internal: v.internal,
        ipv4: v.ipv4,
        ipv4_subnet: v.ipv4_subnet,
        ipv4_gateway: v.ipv4_gateway,
        ipv6: v.ipv6,
        ipv6_subnet: v.ipv6_subnet,
        ipv6_gateway: v.ipv6_gateway,
        options: parseKVText(v.options_text),
        labels: parseKVText(v.labels_text),
      };
      const res = await createDockerNetwork(input);
      message.success(`网络 ${res.name} 已创建`);
      onCreated();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "创建网络失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="创建网络"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="创建"
      confirmLoading={submitting}
      width={640}
      destroyOnHidden
      maskClosable={false}
      afterOpenChange={(visible) => {
        if (visible) {
          form.resetFields();
        }
      }}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{
          driver: "bridge",
          internal: false,
          ipv4: true,
          ipv6: false,
        }}
        preserve={false}
      >
        <div className="docker-create-grid">
          <Form.Item
            name="name"
            label="网络名"
            rules={[
              { required: true, message: "请输入网络名" },
              {
                pattern: /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/,
                message: "字母数字开头，仅含字母数字 _ . -",
              },
            ]}
          >
            <Input placeholder="例如 app-net" maxLength={128} allowClear />
          </Form.Item>
          <Form.Item name="driver" label="驱动">
            <Select options={DRIVER_OPTIONS} />
          </Form.Item>
        </div>
        <div className="docker-create-switches">
          <Form.Item name="ipv4" label="启用 IPv4" valuePropName="checked">
            <Switch size="small" />
          </Form.Item>
          <Form.Item name="ipv6" label="启用 IPv6" valuePropName="checked">
            <Switch size="small" />
          </Form.Item>
          <Form.Item
            name="internal"
            label="内部网络"
            valuePropName="checked"
            tooltip="开启后仅允许网络内互联，不对外部网络通信"
          >
            <Switch size="small" />
          </Form.Item>
        </div>
        {ipv4 && (
          <div className="docker-create-grid">
            <Form.Item
              name="ipv4_subnet"
              label="IPv4 子网"
              extra="留空由 Docker 自动分配"
            >
              <Input placeholder="172.30.0.0/16" allowClear />
            </Form.Item>
            <Form.Item
              name="ipv4_gateway"
              label="IPv4 网关"
              extra="留空由 Docker 分配"
            >
              <Input placeholder="172.30.0.1" allowClear />
            </Form.Item>
          </div>
        )}
        {ipv6 && (
          <div className="docker-create-grid">
            <Form.Item
              name="ipv6_subnet"
              label="IPv6 子网"
              extra="留空由 Docker 自动分配；需 daemon 启用 IPv6"
            >
              <Input placeholder="fd00:abcd::/64" allowClear />
            </Form.Item>
            <Form.Item
              name="ipv6_gateway"
              label="IPv6 网关"
              extra="留空由 Docker 分配"
            >
              <Input placeholder="fd00:abcd::1" allowClear />
            </Form.Item>
          </div>
        )}
        <Form.Item
          name="options_text"
          label="驱动选项"
          extra="每行一条 KEY=VALUE，例如 com.docker.network.bridge.name=br-app"
        >
          <Input.TextArea rows={2} placeholder="每行一条 KEY=VALUE" />
        </Form.Item>
        <Form.Item name="labels_text" label="标签" extra="每行一条 KEY=VALUE">
          <Input.TextArea rows={2} placeholder="每行一条 KEY=VALUE" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
