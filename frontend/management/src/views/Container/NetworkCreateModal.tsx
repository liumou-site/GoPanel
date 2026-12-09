/** 创建网络弹窗：名称 / 驱动 / IPv4 / IPv6 双栈子网 / 驱动选项 / 标签（ISSUE #93） */
import { useState } from "react";
import { Alert, Form, Input, Modal, Select, Switch, message } from "antd";
import { createDockerNetwork } from "@/api/container_network";
import type { DockerNetworkCreateInput } from "@/types/container/network";
import { reportError } from "@/utils/error";
import { gatewayForSubnet } from "@/utils/netSubnet";
import { parseKVText } from "./kvText";
import { SubnetFields } from "./NetworkSubnetFields";
import { useDaemonIPv6 } from "./useDaemonIPv6";
import EngineTargetSelect from "./EngineTargetSelect";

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
  endpoint?: string;
}

const DRIVER_OPTIONS = [
  { value: "bridge", label: "bridge（默认桥接）" },
  { value: "host", label: "host（宿主网络）" },
  { value: "none", label: "none（无网络）" },
  { value: "overlay", label: "overlay（集群覆盖）" },
  { value: "macvlan", label: "macvlan（物理网卡直连）" },
];

/** 各协议的默认子网（IPv4 取 24 位小网，IPv6 取 ULA 私网段） */
const DEFAULT_SUBNET = { ipv4: "172.30.0.0/24", ipv6: "fd00::/64" } as const;

/** 默认子网对应的网关（网段内第一个地址，与 Docker 的取法一致） */
const DEFAULT_GATEWAY = {
  ipv4: gatewayForSubnet(DEFAULT_SUBNET.ipv4) ?? "",
  ipv6: gatewayForSubnet(DEFAULT_SUBNET.ipv6) ?? "",
};

export default function NetworkCreateModal({
  open,
  onCancel,
  onCreated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);
  const ipv4 = Form.useWatch("ipv4", form);
  const ipv6 = Form.useWatch("ipv6", form);
  // daemon 的 IPv6 状态：勾了 IPv6 但没开时提前告知，别等提交后吃一句报错
  const daemonIPv6 = useDaemonIPv6();

  /**
   * 预填某协议的默认网段（子网 + 网关）。
   *
   * 多数人不知道 /24 与 IPv6 该填什么，空着让 Docker 猜反而更容易建出无法固定
   * IP 的网络；这里按「开箱可用」填好，用户只改真正需要改的那部分。
   */
  const fillDefaultSubnet = (family: "ipv4" | "ipv6") => {
    form.setFieldsValue({
      [`${family}_subnet`]: DEFAULT_SUBNET[family],
      [`${family}_gateway`]: DEFAULT_GATEWAY[family],
    } as Partial<FormValues>);
  };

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
        endpoint: v.endpoint,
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
      mask={{ closable: false }}
      afterOpenChange={(visible) => {
        if (!visible) return;
        // 先清干净上一轮的值再预填默认网段：IPv4 默认勾选，开窗即填；
        // IPv6 等用户勾上再填
        form.resetFields();
        fillDefaultSubnet("ipv4");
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
          ipv4_subnet: DEFAULT_SUBNET.ipv4,
          ipv4_gateway: DEFAULT_GATEWAY.ipv4,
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
          <Form.Item
            name="endpoint"
            label="目标引擎"
            extra="留空表示当前默认引擎"
          >
            <EngineTargetSelect open={open} />
          </Form.Item>
          <Form.Item name="driver" label="驱动">
            <Select options={DRIVER_OPTIONS} />
          </Form.Item>
        </div>
        <div className="docker-create-switches">
          <Form.Item name="ipv4" label="启用 IPv4" valuePropName="checked">
            <Switch
              size="small"
              onChange={(checked) => {
                if (checked) fillDefaultSubnet("ipv4");
              }}
            />
          </Form.Item>
          <Form.Item
            name="ipv6"
            label="启用 IPv6"
            valuePropName="checked"
            tooltip="需 Docker daemon 启用 IPv6，否则创建会失败"
          >
            <Switch
              size="small"
              onChange={(checked) => {
                if (checked) fillDefaultSubnet("ipv6");
              }}
            />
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
          <SubnetFields
            family="ipv4"
            subnetName="ipv4_subnet"
            gatewayName="ipv4_gateway"
          />
        )}
        {ipv6 && (
          <>
            {daemonIPv6 === false && (
              <Alert
                type="warning"
                showIcon
                style={{ marginBottom: 12 }}
                title="Docker 守护进程未启用 IPv6"
                description={
                  <>
                    当前 daemon 的 IPv6 是关闭的，创建 IPv6 网络会失败。
                    请先到「配置」标签页开启 IPv6（地址池可填
                    fd00:abcd::/64）并重启 Docker；若你确定已在别处开启 （如
                    Docker Desktop），可忽略本提示直接提交。
                  </>
                }
              />
            )}
            <SubnetFields
              family="ipv6"
              subnetName="ipv6_subnet"
              gatewayName="ipv6_gateway"
            />
          </>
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
