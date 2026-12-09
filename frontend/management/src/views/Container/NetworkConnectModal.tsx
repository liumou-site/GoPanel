/** 把容器接入网络的弹窗：容器选择 / 静态地址 / 别名（ISSUE #93） */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Select, message } from "antd";
import { connectDockerNetwork } from "@/api/container_network";
import { getDockerContainers } from "@/api/container";
import type { DockerContainerItem } from "@/types/container/response";
import { reportError } from "@/utils/error";
import { isIPv4, isIPv6 } from "@/utils/netLiteral";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  networkId: string; /** 目标网络 ID（必填） */
  endpoint?: string; /** 目标网络所属引擎端点 */
  onCancel: () => void; /** 取消回调（必填） */
  onDone: () => void; /** 连接成功回调（父组件刷新详情）（必填） */
}

interface FormValues {
  container: string;
  ipv4_address?: string;
  ipv6_address?: string;
  aliases_text?: string;
}

/** 静态地址校验：留空即自动分配，填了则必须是所属协议的合法字面量 */
function addressRule(family: "ipv4" | "ipv6") {
  const label = family === "ipv6" ? "IPv6" : "IPv4";
  const check = family === "ipv6" ? isIPv6 : isIPv4;
  return (_rule: unknown, value: string | undefined) => {
    const text = (value ?? "").trim();
    if (!text || check(text)) return Promise.resolve();
    return Promise.reject(new Error(`请输入合法的 ${label} 地址`));
  };
}

export default function NetworkConnectModal({
  open,
  networkId,
  endpoint,
  onCancel,
  onDone,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [containers, setContainers] = useState<DockerContainerItem[]>([]);
  const [submitting, setSubmitting] = useState(false);

  // 打开时拉取容器列表（含已停止，供接入后启动）；失败不阻断手动输入
  useEffect(() => {
    if (!open) return;
    getDockerContainers({ all: 1 })
      .then((res) => setContainers(res.items))
      .catch((e) => console.error(reportError(e, "加载容器列表失败")));
  }, [open]);

  const submit = async () => {
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      await connectDockerNetwork(
        networkId,
        {
          container: v.container,
          ipv4_address: v.ipv4_address,
          ipv6_address: v.ipv6_address,
          aliases: (v.aliases_text ?? "")
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean),
        },
        endpoint,
      );
      message.success("容器已接入网络");
      onDone();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "连接网络失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="连接容器到网络"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="连接"
      confirmLoading={submitting}
      width={560}
      destroyOnHidden
      afterOpenChange={(visible) => {
        if (visible) {
          form.resetFields();
        }
      }}
    >
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          name="container"
          label="容器"
          rules={[{ required: true, message: "请选择或输入容器" }]}
        >
          <Select
            showSearch
            placeholder="选择容器或输入名称/ID"
            options={containers.map((c) => ({
              value: c.id,
              label: `${c.name}（${c.state}）`,
            }))}
            filterOption={(input, opt) =>
              String(opt?.label ?? "")
                .toLowerCase()
                .includes(input.toLowerCase())
            }
          />
        </Form.Item>
        <div className="docker-create-grid">
          <Form.Item
            name="ipv4_address"
            label="静态 IPv4"
            extra="留空自动分配"
            rules={[{ validator: addressRule("ipv4") }]}
          >
            <Input placeholder="172.30.0.5" allowClear className="pm-mono" />
          </Form.Item>
          <Form.Item
            name="ipv6_address"
            label="静态 IPv6"
            extra="留空自动分配；例 fd00::5"
            rules={[{ validator: addressRule("ipv6") }]}
          >
            <Input placeholder="fd00::5" allowClear className="pm-mono" />
          </Form.Item>
        </div>
        <Form.Item name="aliases_text" label="网络别名" extra="英文逗号分隔">
          <Input placeholder="web,api" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
