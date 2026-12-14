/** 镜像构建弹窗：宿主机上下文目录 + Dockerfile + 标签 + 构建参数 */
import { MinusCircleOutlined, PlusOutlined } from "@ant-design/icons";
import {
  Button,
  Form,
  Input,
  Modal,
  Space,
  Switch,
  Typography,
  message,
} from "antd";
import { useState } from "react";
import { buildDockerImage } from "@/api/container";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  endpoint?: string;
  onCancel: () => void;
  onTaskCreated: (taskId: string, title: string) => void;
}

interface BuildFormValues {
  context_path: string;
  dockerfile?: string;
  tags: string;
  target?: string;
  build_args?: { key: string; value: string }[];
  no_cache?: boolean;
  pull?: boolean;
}

export default function ImageBuildModal({
  open,
  endpoint,
  onCancel,
  onTaskCreated,
}: Props) {
  const [form] = Form.useForm<BuildFormValues>();
  const [submitting, setSubmitting] = useState(false);

  const submit = async (values: BuildFormValues) => {
    const tags = values.tags
      .split(/[,\n]/)
      .map((tag) => tag.trim())
      .filter(Boolean);
    if (!tags.length) {
      message.error("至少填写一个镜像标签，例如 app:latest");
      return;
    }
    setSubmitting(true);
    try {
      const { task_id } = await buildDockerImage({
        endpoint,
        context_path: values.context_path.trim(),
        dockerfile: values.dockerfile?.trim() || "Dockerfile",
        tags,
        build_args: (values.build_args || []).filter((arg) => arg?.key),
        no_cache: values.no_cache,
        pull: values.pull,
        target: values.target?.trim() || undefined,
      });
      form.resetFields();
      onTaskCreated(task_id, `构建镜像：${tags[0]}`);
      onCancel();
    } catch (err) {
      message.error(reportError(err, "创建构建任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="构建镜像"
      open={open}
      onCancel={onCancel}
      onOk={() => form.submit()}
      confirmLoading={submitting}
      okText="开始构建"
      destroyOnHidden
      width={620}
    >
      <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
        构建上下文必须是面板所在宿主机的目录；上下文会打包发送给目标引擎，
        构建日志在进度弹窗与任务中心实时查看。
      </Typography.Paragraph>
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => void submit(values)}
        initialValues={{
          dockerfile: "Dockerfile",
          no_cache: false,
          pull: false,
          build_args: [],
        }}
      >
        <Form.Item
          name="context_path"
          label="构建上下文目录"
          rules={[{ required: true, message: "请填写宿主机绝对目录" }]}
        >
          <Input placeholder="/opt/gopanel/build/my-app" />
        </Form.Item>
        <Space size={12} style={{ width: "100%" }} align="start">
          <Form.Item
            name="dockerfile"
            label="Dockerfile"
            style={{ width: 240 }}
            extra="相对上下文目录"
          >
            <Input placeholder="Dockerfile" />
          </Form.Item>
          <Form.Item
            name="target"
            label="目标阶段"
            style={{ width: 240 }}
            extra="多阶段构建可留空"
          >
            <Input placeholder="production" />
          </Form.Item>
        </Space>
        <Form.Item
          name="tags"
          label="镜像标签"
          rules={[{ required: true, message: "至少一个标签" }]}
          extra="多个标签用逗号或换行分隔"
        >
          <Input placeholder="my-app:latest,my-app:1.0" />
        </Form.Item>
        <Space size={24} style={{ marginBottom: 12 }}>
          <Form.Item
            name="no_cache"
            label="禁用缓存"
            valuePropName="checked"
            style={{ marginBottom: 0 }}
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="pull"
            label="拉取最新基础镜像"
            valuePropName="checked"
            style={{ marginBottom: 0 }}
          >
            <Switch />
          </Form.Item>
        </Space>
        <Form.List name="build_args">
          {(fields, { add, remove }) => (
            <Form.Item label="构建参数（--build-arg）">
              <Space direction="vertical" size={6} style={{ width: "100%" }}>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline">
                    <Form.Item
                      name={[field.name, "key"]}
                      rules={[{ required: true, message: "参数名" }]}
                      style={{ marginBottom: 0 }}
                    >
                      <Input placeholder="KEY" style={{ width: 200 }} />
                    </Form.Item>
                    <Form.Item
                      name={[field.name, "value"]}
                      style={{ marginBottom: 0 }}
                    >
                      <Input placeholder="VALUE" style={{ width: 300 }} />
                    </Form.Item>
                    <Button
                      type="text"
                      danger
                      icon={<MinusCircleOutlined />}
                      onClick={() => remove(field.name)}
                    />
                  </Space>
                ))}
                <Button
                  type="dashed"
                  icon={<PlusOutlined />}
                  onClick={() => add({ key: "", value: "" })}
                  block
                >
                  添加构建参数
                </Button>
              </Space>
            </Form.Item>
          )}
        </Form.List>
      </Form>
    </Modal>
  );
}
