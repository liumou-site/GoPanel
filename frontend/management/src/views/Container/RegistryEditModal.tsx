/** Docker 镜像仓库新增 / 编辑弹窗 */
import { useEffect } from "react";
import { Form, Input, Modal, Radio, Switch, Typography, message } from "antd";
import {
  createDockerRegistry,
  updateDockerRegistry,
} from "@/api/container_registry";
import type {
  DockerRegistryInput,
  DockerRegistryItem,
} from "@/types/container/registry";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  /** 编辑目标；null 表示新增 */
  target: DockerRegistryItem | null;
  onCancel: () => void;
  /** 保存成功后回调（关闭弹窗并刷新列表） */
  onDone: () => void;
}

interface FormValues {
  name: string;
  url: string;
  protocol: "https" | "http";
  auth: boolean;
  username?: string;
  password?: string;
}

export default function RegistryEditModal({
  open,
  target,
  onCancel,
  onDone,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const auth = Form.useWatch("auth", form);
  const editing = target !== null;

  /** 打开时初始化表单：编辑回填（密码不回填），新增给默认值 */
  useEffect(() => {
    if (!open) {
      return;
    }
    if (target) {
      form.setFieldsValue({
        name: target.name,
        url: target.url,
        protocol: target.protocol,
        auth: target.auth,
        username: target.username,
        password: "",
      });
    } else {
      form.setFieldsValue({
        name: "",
        url: "",
        protocol: "https",
        auth: false,
        username: "",
        password: "",
      });
    }
  }, [open, target, form]);

  const submit = async () => {
    const values = await form.validateFields();
    const data: DockerRegistryInput = {
      name: values.name.trim(),
      url: values.url.trim(),
      protocol: values.protocol,
      auth: values.auth,
      username: values.auth ? values.username?.trim() : "",
      password: values.password || "",
    };
    try {
      if (editing) {
        await updateDockerRegistry(target.id, data);
        message.success(`已更新仓库 ${data.name}`);
      } else {
        await createDockerRegistry(data);
        message.success(`已添加仓库 ${data.name}`);
      }
      onDone();
    } catch (err) {
      message.error(
        reportError(err, editing ? "更新镜像仓库失败" : "添加镜像仓库失败"),
      );
    }
  };

  return (
    <Modal
      title={editing ? `编辑仓库：${target.name}` : "新增镜像仓库"}
      open={open}
      onCancel={onCancel}
      onOk={submit}
      okText="保存"
      cancelText="取消"
      destroyOnHidden
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="name"
          label="名称"
          rules={[{ required: true, message: "请输入名称" }]}
        >
          <Input maxLength={100} placeholder="如：内网 Harbor" />
        </Form.Item>
        <Form.Item
          name="url"
          label="仓库地址"
          rules={[
            { required: true, message: "请输入仓库地址" },
            {
              pattern: /^[a-zA-Z0-9.[\]:-]+$/,
              message: "只填 host[:port]，不含路径、账号与协议前缀",
            },
          ]}
          extra={
            <Typography.Text type="secondary">
              拉取时镜像名形如{" "}
              <Typography.Text code>{`<地址>/nginx`}</Typography.Text>
            </Typography.Text>
          }
        >
          <Input maxLength={255} placeholder="registry.example.com:5000" />
        </Form.Item>
        <Form.Item name="protocol" label="协议">
          <Radio.Group
            options={[
              { value: "https", label: "HTTPS（默认）" },
              { value: "http", label: "HTTP" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="auth"
          label="需要认证"
          valuePropName="checked"
          extra="私有仓库开启，凭据加密落库；匿名仓库（如镜像加速代理）保持关闭"
        >
          <Switch />
        </Form.Item>
        {auth && (
          <>
            <Form.Item
              name="username"
              label="用户名"
              rules={[{ required: true, message: "请输入用户名" }]}
              extra="CNB 制品库固定填 cnb；其它仓库填实际用户名"
            >
              <Input maxLength={100} autoComplete="off" />
            </Form.Item>
            <Form.Item
              name="password"
              label={editing ? "密码" : "密码"}
              extra={
                editing
                  ? "CNB 等制品库请填访问令牌；留空表示保持原密码不变"
                  : "CNB 等制品库请填访问令牌（Token），不是登录密码"
              }
            >
              <Input.Password
                maxLength={100}
                autoComplete="new-password"
                placeholder={editing ? "留空保持不变" : "请输入密码"}
              />
            </Form.Item>
          </>
        )}
      </Form>
    </Modal>
  );
}
