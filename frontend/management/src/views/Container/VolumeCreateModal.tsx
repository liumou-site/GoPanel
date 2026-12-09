/** 创建卷弹窗：名称 / 驱动 / 驱动选项 / 标签 */
import { useState } from "react";
import { AutoComplete, Form, Input, Modal, message } from "antd";
import { createDockerVolume } from "@/api/container_volume";
import type { DockerVolumeCreateInput } from "@/types/container/volume";
import { reportError } from "@/utils/error";
import { parseKVText } from "./kvText";
import EngineTargetSelect from "./EngineTargetSelect";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onCreated: () => void; /** 创建成功回调（父组件刷新列表）（必填） */
}

interface FormValues {
  name: string;
  driver?: string;
  options_text?: string;
  labels_text?: string;
  endpoint?: string;
}

/** 常见卷驱动（其余可手填，需宿主机已安装对应插件） */
const DRIVER_OPTIONS = [
  { value: "local", label: "local（本地存储，默认）" },
  { value: "local-persist", label: "local-persist（固定宿主目录）" },
  { value: "nfs", label: "nfs（网络文件系统）" },
  { value: "cifs", label: "cifs（SMB 共享）" },
];

export default function VolumeCreateModal({
  open,
  onCancel,
  onCreated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);

  const submit = async () => {
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      const input: DockerVolumeCreateInput = {
        name: v.name.trim(),
        driver: v.driver?.trim() || undefined,
        options: parseKVText(v.options_text),
        labels: parseKVText(v.labels_text),
        endpoint: v.endpoint,
      };
      const res = await createDockerVolume(input);
      message.success(`卷 ${res.name} 已创建`);
      onCreated();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "创建卷失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="创建卷"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="创建"
      confirmLoading={submitting}
      width={560}
      destroyOnHidden
      mask={{ closable: false }}
      afterOpenChange={(visible) => {
        if (visible) form.resetFields();
      }}
    >
      <Form form={form} layout="vertical" preserve={false}>
        <Form.Item
          name="name"
          label="卷名"
          rules={[
            { required: true, message: "请输入卷名" },
            {
              pattern: /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/,
              message: "字母数字开头，仅含字母数字 _ . -",
            },
          ]}
        >
          <Input placeholder="例如 app_data" maxLength={255} allowClear />
        </Form.Item>
        <Form.Item
          name="endpoint"
          label="目标引擎"
          extra="留空表示当前默认引擎"
        >
          <EngineTargetSelect open={open} />
        </Form.Item>
        <Form.Item
          name="driver"
          label="驱动"
          extra="留空使用 local；nfs / cifs 等需宿主机已安装对应卷驱动插件"
        >
          <AutoComplete
            options={DRIVER_OPTIONS}
            placeholder="local"
            allowClear
            filterOption={(input, option) =>
              (option?.value ?? "")
                .toString()
                .toLowerCase()
                .includes(input.toLowerCase())
            }
          />
        </Form.Item>
        <Form.Item
          name="options_text"
          label="驱动选项"
          extra="每行一条 KEY=VALUE，例如 type=nfs 或 device=:/export/data"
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
