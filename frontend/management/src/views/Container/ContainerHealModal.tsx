/** 容器健康自愈策略：unhealthy 自动重启，窗口内限制次数 */
import { Form, InputNumber, Modal, Switch, Typography, message } from "antd";
import { useEffect, useState } from "react";
import {
  getContainerHealPolicy,
  saveContainerHealPolicy,
} from "@/api/container";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  containerId: string;
  containerName: string;
  endpoint?: string;
  onClose: () => void;
}

interface Values {
  enabled: boolean;
  max_restarts: number;
  window_minutes: number;
}

export default function ContainerHealModal({
  open,
  containerId,
  containerName,
  endpoint,
  onClose,
}: Props) {
  const [form] = Form.useForm<Values>();
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!open) return;
    setLoading(true);
    getContainerHealPolicy(containerId, endpoint)
      .then((policy) =>
        form.setFieldsValue({
          enabled: policy.enabled,
          max_restarts: policy.max_restarts || 3,
          window_minutes: policy.window_minutes || 30,
        }),
      )
      .catch((err) => message.error(reportError(err, "读取自愈策略失败")))
      .finally(() => setLoading(false));
  }, [open, containerId, endpoint, form]);

  const submit = async () => {
    const values = await form.validateFields();
    setLoading(true);
    try {
      await saveContainerHealPolicy({
        container_id: containerId,
        endpoint,
        enabled: values.enabled,
        max_restarts: values.max_restarts,
        window_minutes: values.window_minutes,
      });
      message.success(values.enabled ? "已开启健康自愈" : "已关闭健康自愈");
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存自愈策略失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      title={`健康自愈 · ${containerName}`}
      open={open}
      onCancel={onClose}
      onOk={() => void submit()}
      okText="保存"
      confirmLoading={loading}
      destroyOnHidden
      // 从详情抽屉打开时，抽屉与 Modal 默认同为 1000 层，Modal 会被抽屉压在下面；
      // 抬高一层保证自愈表单完整显示。
      zIndex={1200}
      width={520}
    >
      <Typography.Paragraph type="secondary">
        面板每 30 秒检查一次容器健康状态；连续 unhealthy 时自动重启。
        未配置健康检查的容器不会触发自愈。
      </Typography.Paragraph>
      <Form form={form} layout="vertical">
        <Form.Item
          name="enabled"
          label="启用健康异常自动重启"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          name="max_restarts"
          label="统计窗口内最多重启次数"
          rules={[{ required: true }]}
        >
          <InputNumber min={1} max={20} style={{ width: 180 }} />
        </Form.Item>
        <Form.Item
          name="window_minutes"
          label="统计窗口（分钟）"
          rules={[{ required: true }]}
        >
          <InputNumber min={1} max={1440} style={{ width: 180 }} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
