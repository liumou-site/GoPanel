/** 新建 Docker Buildx 构建器弹窗 */
import { useState } from "react";
import { Checkbox, Form, Input, Modal, Select, message } from "antd";
import { createDockerBuilder } from "@/api/container_builder";
import type { DockerBuilderCreateInput } from "@/types/container/builder";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  onCancel: () => void;
  onCreated: () => void;
}

interface FormValues {
  name?: string;
  driver?: string;
  endpoint?: string;
  node?: string;
  platforms_text?: string;
  driver_opts_text?: string;
  buildkitd_flags?: string;
  registry_mirrors_text?: string;
  use?: boolean;
  bootstrap?: boolean;
}

const DRIVER_OPTIONS = [
  {
    value: "docker-container",
    label: "docker-container（独立 BuildKit 容器）",
  },
  { value: "kubernetes", label: "kubernetes" },
  { value: "remote", label: "remote" },
];

function splitLines(value?: string): string[] {
  return (value ?? "")
    .split(/\r?\n/)
    .map((item) => item.trim())
    .filter(Boolean);
}

export default function BuilderCreateModal({
  open,
  onCancel,
  onCreated,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [submitting, setSubmitting] = useState(false);

  const submit = async () => {
    const v = form.getFieldsValue();
    setSubmitting(true);
    try {
      const input: DockerBuilderCreateInput = {
        name: v.name?.trim() ?? "",
        driver: v.driver || "docker-container",
        endpoint: v.endpoint?.trim() ?? "",
        node: v.node?.trim() ?? "",
        platforms: (v.platforms_text ?? "")
          .split(/[\s,，]+/)
          .map((item) => item.trim())
          .filter(Boolean),
        driver_opts: splitLines(v.driver_opts_text),
        buildkitd_flags: v.buildkitd_flags?.trim() ?? "",
        registry_mirrors: splitLines(v.registry_mirrors_text),
        use: !!v.use,
        bootstrap: !!v.bootstrap,
      };
      const res = await createDockerBuilder(input);
      message.success(`构建器 ${res.name} 已创建`);
      onCreated();
      onCancel();
    } catch (e) {
      message.error(reportError(e, "创建构建器失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新建构建器"
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="创建"
      confirmLoading={submitting}
      width={600}
      destroyOnHidden
      mask={{ closable: false }}
      afterOpenChange={(visible) => {
        if (visible) form.resetFields();
      }}
    >
      <Form
        form={form}
        layout="vertical"
        preserve={false}
        initialValues={{
          driver: "docker-container",
          use: false,
          bootstrap: false,
        }}
      >
        <Form.Item name="name" label="名称">
          <Input placeholder="例如 ci-builder" maxLength={64} allowClear />
        </Form.Item>
        <Form.Item name="driver" label="驱动">
          <Select options={DRIVER_OPTIONS} />
        </Form.Item>
        <Form.Item
          name="endpoint"
          label="目标端点 / 上下文"
          extra="留空使用当前 Docker 上下文；也可填 unix:///var/run/docker.sock 或 Docker Context 名称"
        >
          <Input placeholder="留空使用当前 Docker 上下文" allowClear />
        </Form.Item>
        <Form.Item
          name="node"
          label="节点名称"
          extra="可选，留空由 buildx 自动命名"
        >
          <Input placeholder="例如 node-0" maxLength={64} allowClear />
        </Form.Item>
        <Form.Item
          name="platforms_text"
          label="构建平台"
          extra="多个平台用逗号或空格分隔，例如 linux/amd64, linux/arm64"
        >
          <Input placeholder="linux/amd64, linux/arm64" allowClear />
        </Form.Item>
        <Form.Item
          name="driver_opts_text"
          label="驱动选项"
          extra="每行一条 KEY=VALUE，例如 image=moby/buildkit:latest"
        >
          <Input.TextArea rows={2} placeholder="image=moby/buildkit:latest" />
        </Form.Item>
        <Form.Item name="buildkitd_flags" label="BuildKit 启动参数">
          <Input placeholder="例如 --debug" allowClear />
        </Form.Item>
        <Form.Item
          name="registry_mirrors_text"
          label="镜像加速地址"
          extra="每行一个地址，用于加速 Docker Hub 镜像拉取，例如 https://docker.1ms.run（最多 8 个）"
        >
          <Input.TextArea rows={2} placeholder="https://docker.1ms.run" />
        </Form.Item>
        <Form.Item name="use" valuePropName="checked">
          <Checkbox>创建后设为当前构建器</Checkbox>
        </Form.Item>
        <Form.Item name="bootstrap" valuePropName="checked">
          <Checkbox>创建后立即启动构建器</Checkbox>
        </Form.Item>
      </Form>
    </Modal>
  );
}
