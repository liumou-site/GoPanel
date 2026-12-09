/**
 * 更新网络配置弹窗：IPv4 / IPv6 开关、子网、网关、内部标记、驱动选项与标签。
 *
 * 为什么整屏字段都预填：Docker 对已建网络只接受整体替换，本弹窗提交的是一次
 * 重建 —— 字段留空会被理解成「清空」而不是「不改」。故所有可改字段都从详情
 * 带出原值，用户改动的那一处才是真正的差异。
 *
 * 改子网 / 网关会连带重建网络（网络 ID 变化、已接入容器全部断开），因此走
 * 二次确认并带 `force`；只改开关 / 选项时也得断开容器，提示里说清楚了。
 */
import { useState } from "react";
import { Alert, Checkbox, Form, Input, Modal, Switch, message } from "antd";
import { updateDockerNetwork } from "@/api/container_network";
import type { DockerNetworkUpdateInput } from "@/types/container/network";
import type { DockerNetworkDetail } from "@/types/container/detail";
import { reportError } from "@/utils/error";
import { familySubnet, gatewayForSubnet } from "@/utils/netSubnet";
import { SubnetFields } from "./NetworkSubnetFields";
import { kvTextOf, parseKVText } from "./kvText";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  detail: DockerNetworkDetail | null; /** 目标网络详情（必填，原值来源） */
  onCancel: () => void; /** 取消回调（必填） */
  onUpdated: () => void; /** 更新成功回调（父组件刷新）（必填） */
}

interface FormValues {
  ipv4: boolean;
  ipv4_subnet?: string;
  ipv4_gateway?: string;
  ipv6: boolean;
  ipv6_subnet?: string;
  ipv6_gateway?: string;
  internal: boolean;
  options_text?: string;
  labels_text?: string;
}

/** 从详情里取某协议的子网 / 网关原值 */
function subnetOf(detail: DockerNetworkDetail, family: "ipv4" | "ipv6") {
  const hit = (detail.subnets ?? []).find(
    (s) => familySubnet(s.subnet, family) !== null,
  );
  return { subnet: hit?.subnet ?? "", gateway: hit?.gateway ?? "" };
}

/** 详情 → 表单初始值（所有可改字段都预填，避免被当成清空） */
function initialValues(detail: DockerNetworkDetail): FormValues {
  const v4 = subnetOf(detail, "ipv4");
  const v6 = subnetOf(detail, "ipv6");
  return {
    ipv4: detail.ipv4,
    ipv4_subnet: v4.subnet,
    ipv4_gateway: v4.gateway,
    ipv6: detail.ipv6,
    ipv6_subnet: v6.subnet,
    ipv6_gateway: v6.gateway,
    internal: detail.internal,
    options_text: kvTextOf(detail.options),
    labels_text: kvTextOf(detail.labels),
  };
}

/** 本次提交是否动过子网 / 网关（决定是否要求二次确认） */
function subnetTouched(v: FormValues, detail: DockerNetworkDetail): boolean {
  const v4 = subnetOf(detail, "ipv4");
  const v6 = subnetOf(detail, "ipv6");
  return (
    familySubnet(v.ipv4_subnet, "ipv4") !== familySubnet(v4.subnet, "ipv4") ||
    (v.ipv4_gateway ?? "") !== (v4.gateway ?? "") ||
    familySubnet(v.ipv6_subnet, "ipv6") !== familySubnet(v6.subnet, "ipv6") ||
    (v.ipv6_gateway ?? "") !== (v6.gateway ?? "")
  );
}

export default function NetworkUpdateModal({
  open,
  detail,
  onCancel,
  onUpdated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);
  const [force, setForce] = useState(false);
  const ipv4 = Form.useWatch("ipv4", form);
  const ipv6 = Form.useWatch("ipv6", form);

  /** 勾上某协议但还没有网段时，按默认网段补一份 */
  const fillDefaultSubnet = (family: "ipv4" | "ipv6") => {
    const current = form.getFieldValue(`${family}_subnet`) as
      string | undefined;
    if (current) return;
    const fallback = family === "ipv4" ? "172.30.0.0/24" : "fd00::/64";
    form.setFieldsValue({
      [`${family}_subnet`]: fallback,
      [`${family}_gateway`]: gatewayForSubnet(fallback) ?? "",
    } as Partial<FormValues>);
  };

  const submit = async () => {
    const v = await form.validateFields();
    const touched = detail ? subnetTouched(v, detail) : false;
    const payload: DockerNetworkUpdateInput = {
      ipv4: v.ipv4,
      ipv4_subnet: v.ipv4 ? (v.ipv4_subnet ?? "") : "",
      ipv4_gateway: v.ipv4 ? (v.ipv4_gateway ?? "") : "",
      ipv6: v.ipv6,
      ipv6_subnet: v.ipv6 ? (v.ipv6_subnet ?? "") : "",
      ipv6_gateway: v.ipv6 ? (v.ipv6_gateway ?? "") : "",
      internal: v.internal,
      options: parseKVText(v.options_text),
      labels: parseKVText(v.labels_text),
      force: touched,
    };
    setSubmitting(true);
    try {
      const res = await updateDockerNetwork(
        detail?.id ?? "",
        payload,
        detail?.endpoint,
      );
      message.success(
        res.changed
          ? `网络 ${res.name} 已更新（已重建，请重新接入容器）`
          : "配置无改动，未做任何变更",
      );
      onUpdated();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "更新网络失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={detail ? `更新网络 ${detail.name}` : "更新网络"}
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="保存并应用"
      okButtonProps={{ disabled: !force }}
      confirmLoading={submitting}
      width={640}
      destroyOnHidden
      mask={{ closable: false }}
      afterOpenChange={(visible) => {
        if (!visible) return;
        setForce(false);
        form.resetFields();
        if (detail) form.setFieldsValue(initialValues(detail));
      }}
    >
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 12 }}
        title="Docker 不支持就地修改网络"
        description="保存会删除并按新配置重建同名网络：已接入的容器会被断开（需重新接入），网络 ID 会变。重建前请确认没有容器仍在使用该网络。"
      />
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          name="force"
          valuePropName="checked"
          style={{ marginBottom: 8 }}
        >
          <Checkbox
            checked={force}
            onChange={(e) => setForce(e.target.checked)}
          >
            我已确认，允许重建该网络
          </Checkbox>
        </Form.Item>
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
            tooltip="需 Docker daemon 已开启 IPv6（Docker 配置页可开），否则创建会失败"
          >
            <Switch
              size="small"
              onChange={(checked) => {
                if (checked) fillDefaultSubnet("ipv6");
              }}
            />
          </Form.Item>
          <Form.Item name="internal" label="内部网络" valuePropName="checked">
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
          <SubnetFields
            family="ipv6"
            subnetName="ipv6_subnet"
            gatewayName="ipv6_gateway"
          />
        )}
        <Form.Item
          name="options_text"
          label="驱动选项"
          extra="每行一条 KEY=VALUE（整组替换）"
        >
          <Input.TextArea rows={2} />
        </Form.Item>
        <Form.Item
          name="labels_text"
          label="标签"
          extra="每行一条 KEY=VALUE（整组替换）"
        >
          <Input.TextArea rows={2} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
