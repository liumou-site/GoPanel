/** 创建自定义编排弹窗：项目名 + compose YAML（默认模板），提交后任务化执行 */

import { useState } from "react";
import { Form, Input, message, Modal } from "antd";
import { createDockerCompose } from "@/api/container_compose";
import { reportError } from "@/utils/error";

/** 新建编排的默认模板（最小可启动示例） */
export const COMPOSE_TEMPLATE = `services:
  web:
    image: nginx:stable-alpine
    container_name: web
    ports:
      - "8080:80"
    restart: unless-stopped
`;

interface ComposeCreateModalProps {
  /** 弹窗是否打开 */
  open: boolean;
  /** 取消 / 关闭 */
  onCancel: () => void;
  /** 创建成功：携带项目名与任务 ID（父组件打开进度弹窗并选中新项目） */
  onCreated: (name: string, taskId: string) => void;
}

interface CreateFormValues {
  name: string;
  content: string;
}

export default function ComposeCreateModal({
  open,
  onCancel,
  onCreated,
}: ComposeCreateModalProps) {
  const [form] = Form.useForm<CreateFormValues>();
  const [submitting, setSubmitting] = useState(false);

  const submit = async () => {
    const values = await form.validateFields();
    setSubmitting(true);
    try {
      const { name, task_id } = await createDockerCompose({
        name: values.name,
        content: values.content,
      });
      message.success("编排创建任务已提交");
      onCreated(name, task_id);
    } catch (e) {
      message.error(reportError(e, "创建编排失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新建编排"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="创建并启动"
      confirmLoading={submitting}
      width={680}
      destroyOnHidden
      mask={{ closable: false }}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ name: "", content: COMPOSE_TEMPLATE }}
        preserve={false}
      >
        <Form.Item
          name="name"
          label="项目名"
          rules={[
            { required: true, message: "请输入项目名" },
            {
              pattern: /^[a-z0-9][a-z0-9_.-]{0,49}$/,
              message: "小写字母或数字开头，仅含小写字母、数字、- _ .",
            },
          ]}
          extra="项目名即编排目录名（自动转小写），创建于面板工作目录 data/compose/ 下"
        >
          <Input placeholder="例如：web-stack" maxLength={50} allowClear />
        </Form.Item>
        <Form.Item
          name="content"
          label="编排内容（docker-compose.yml）"
          rules={[{ required: true, message: "请输入编排内容" }]}
        >
          <Input.TextArea
            className="pm-mono"
            rows={14}
            spellCheck={false}
            styles={{ textarea: { fontSize: 12 } }}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
