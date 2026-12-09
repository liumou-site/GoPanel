/** 镜像同步弹窗：单选一个 Docker 兼容目标引擎，源端 save → 目标端 load。 */
import { useState } from "react";
import { Alert, Form, Modal, Select, Space, Tag, Typography } from "antd";
import type { DockerImageItem } from "@/types/container/response";
import type { EngineCandidate } from "@/types/manager/settings/container_engine";

interface Props {
  open: boolean;
  images: DockerImageItem[];
  targets: EngineCandidate[];
  sourceEndpoint: string;
  onCancel: () => void;
  onSubmit: (toEndpoint: string) => Promise<void>;
}

export default function SyncImageModal({
  open,
  images,
  targets,
  sourceEndpoint,
  onCancel,
  onSubmit,
}: Props) {
  const [form] = Form.useForm<{ endpoint: string }>();
  const [submitting, setSubmitting] = useState(false);

  const submit = async () => {
    const { endpoint } = await form.validateFields();
    setSubmitting(true);
    try {
      await onSubmit(endpoint);
      form.resetFields();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`同步镜像到其它引擎（${images.length} 个）`}
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="开始同步"
      cancelText="取消"
      confirmLoading={submitting}
      mask={{ closable: !submitting }}
      width={620}
      destroyOnHidden
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ endpoint: undefined }}
      >
        <Alert
          type="info"
          showIcon
          message="源引擎导出、目标引擎加载"
          description="镜像归档经面板内存流式转发，不落盘、不经过镜像仓库；本地构建与离线导入的镜像也能同步。"
          style={{ marginBottom: 16 }}
        />
        <div style={{ marginBottom: 12 }}>
          <Typography.Text type="secondary">待同步镜像：</Typography.Text>
          <Space size={4} wrap style={{ marginTop: 6 }}>
            {images.map((item) => (
              <Tag key={item.id}>{item.tags?.[0] || item.id.slice(0, 20)}</Tag>
            ))}
          </Space>
        </div>
        <Typography.Text type="secondary" code>
          源：{sourceEndpoint || "默认引擎"}
        </Typography.Text>
        <Form.Item
          name="endpoint"
          label="目标引擎"
          rules={[{ required: true, message: "请选择目标引擎" }]}
          style={{ marginTop: 12 }}
        >
          <Select
            showSearch={{ optionFilterProp: "label" }}
            placeholder="选择其它 Docker 兼容引擎"
            options={targets.map((engine) => ({
              value: engine.endpoint,
              label: `${engine.label} · ${engine.endpoint}`,
            }))}
          />
        </Form.Item>
        <Alert
          type="warning"
          showIcon
          message="同名 tag 将被覆盖"
          description="目标引擎已有同名标签时，加载后该标签会指向新镜像，旧镜像可能变为悬空。"
        />
      </Form>
    </Modal>
  );
}
