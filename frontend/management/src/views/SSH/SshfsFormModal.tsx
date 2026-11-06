/** 新增 / 编辑 SSHFS 挂载配置弹窗（表单字段与后端 UpsertRequest 一一对应）。 */
import { useEffect } from "react";
import { Form, Input, InputNumber, Modal, Radio, Switch } from "antd";
import type { SSHFSMount, SSHFSMountUpsert } from "@/types/sshfs";

interface Props {
  open: boolean;
  /** 编辑对象（null = 新增） */
  record: SSHFSMount | null;
  onClose: () => void;
  /** 保存回调（返回是否成功，成功后由父级关闭弹窗） */
  onSave: (id: number | null, payload: SSHFSMountUpsert) => Promise<boolean>;
}

interface FormValues {
  name?: string;
  host: string;
  port?: number;
  user?: string;
  auth_mode: "" | "key" | "password";
  key_path?: string;
  password?: string;
  remote_dir: string;
  mount_point: string;
  options_text?: string;
  enabled: boolean;
  auto_mount: boolean;
}

export default function SshfsFormModal({
  open,
  record,
  onClose,
  onSave,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const authMode = Form.useWatch("auth_mode", form) ?? "";

  useEffect(() => {
    if (!open) return;
    if (record) {
      form.setFieldsValue({
        name: record.name,
        host: record.host,
        port: record.port || undefined,
        user: record.user,
        auth_mode: record.auth_mode || "",
        key_path: record.key_path,
        // 密码不回显：留空表示保留原值
        password: undefined,
        remote_dir: record.remote_dir,
        mount_point: record.mount_point,
        options_text: record.options,
        enabled: record.enabled,
        auto_mount: record.auto_mount,
      });
    } else {
      form.resetFields();
      form.setFieldsValue({ auth_mode: "", enabled: true, auto_mount: true });
    }
  }, [open, record, form]);

  const submit = async () => {
    let values: FormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    const payload: SSHFSMountUpsert = {
      name: values.name,
      host: values.host,
      port: values.port || 0,
      user: values.user,
      auth_mode: values.auth_mode,
      key_path: values.key_path,
      password: values.password || undefined,
      remote_dir: values.remote_dir,
      mount_point: values.mount_point,
      options: (values.options_text || "")
        .split(/\s+/)
        .map((v) => v.trim())
        .filter(Boolean),
      enabled: values.enabled,
      auto_mount: values.auto_mount,
    };
    const okFlag = await onSave(record ? record.id : null, payload);
    if (okFlag) {
      onClose();
    }
  };

  return (
    <Modal
      open={open}
      title={record ? `编辑 SSHFS 挂载：${record.name}` : "新增 SSHFS 挂载"}
      width={640}
      onCancel={onClose}
      onOk={submit}
      destroyOnHidden
      okText="保存"
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ auth_mode: "", enabled: true, auto_mount: true }}
      >
        <Form.Item name="name" label="名称" tooltip="留空自动用 user@host:目录">
          <Input placeholder="例如 备份机数据盘" />
        </Form.Item>
        <Form.Item label="远程主机" required style={{ marginBottom: 0 }}>
          <Input.Group compact>
            <Form.Item
              name="host"
              noStyle
              rules={[{ required: true, message: "请填写远程主机" }]}
            >
              <Input placeholder="IP 或域名" style={{ width: "55%" }} />
            </Form.Item>
            <Form.Item name="port" noStyle>
              <InputNumber
                placeholder="端口（22）"
                min={1}
                max={65535}
                style={{ width: "20%" }}
              />
            </Form.Item>
            <Form.Item name="user" noStyle>
              <Input placeholder="用户（默认当前）" style={{ width: "25%" }} />
            </Form.Item>
          </Input.Group>
        </Form.Item>
        <Form.Item
          name="remote_dir"
          label="远程目录"
          required
          rules={[
            { required: true, message: "请填写远程目录" },
            { pattern: /^\//, message: "必须为绝对路径" },
          ]}
          tooltip="开机自动挂载时会先检查该目录是否存在，不存在则不挂载并在列表给出原因"
        >
          <Input placeholder="/data/backup" />
        </Form.Item>
        <Form.Item
          name="mount_point"
          label="本地挂载点"
          required
          rules={[
            { required: true, message: "请填写本地挂载点" },
            { pattern: /^\//, message: "必须为绝对路径" },
          ]}
          tooltip="目录不存在会自动创建"
        >
          <Input placeholder="/mnt/backup" />
        </Form.Item>
        <Form.Item name="auth_mode" label="认证方式" required>
          <Radio.Group>
            <Radio.Button value="">免密</Radio.Button>
            <Radio.Button value="key">私钥</Radio.Button>
            <Radio.Button value="password">密码</Radio.Button>
          </Radio.Group>
        </Form.Item>
        {authMode === "key" && (
          <Form.Item
            name="key_path"
            label="私钥文件路径"
            required
            rules={[{ required: true, message: "请填写本机私钥文件路径" }]}
            tooltip="本机（面板所在主机）上的私钥绝对路径，公钥需已加入对端 authorized_keys"
          >
            <Input placeholder="/root/.ssh/id_ed25519" />
          </Form.Item>
        )}
        {authMode === "password" && (
          <Form.Item
            name="password"
            label="SSH 密码"
            rules={[
              () => ({
                validator: (_, value) =>
                  value || record
                    ? Promise.resolve()
                    : Promise.reject(new Error("请填写密码")),
              }),
            ]}
            extra={
              record
                ? "留空表示保留原密码"
                : "需本机安装 sshpass；密码经面板密钥体系加密落库"
            }
            tooltip="密码经环境变量传递给 sshpass，不出现在进程列表"
          >
            <Input.Password
              placeholder={record ? "留空保留原密码" : "SSH 登录密码"}
              autoComplete="new-password"
            />
          </Form.Item>
        )}
        <Form.Item
          name="options_text"
          label="额外 sshfs 参数"
          tooltip="以空格分隔，每项作为 -o 参数，例如：ro uid=1000 gid=1000"
        >
          <Input placeholder="ro uid=1000" />
        </Form.Item>
        <Form.Item
          name="enabled"
          label="启用"
          valuePropName="checked"
          tooltip="停用的配置不参与面板启动（设备重启）后的自动检查挂载"
        >
          <Switch checkedChildren="启用" unCheckedChildren="停用" />
        </Form.Item>
        <Form.Item
          name="auto_mount"
          label="开机自动挂载"
          valuePropName="checked"
          tooltip="面板启动（设备重启后）先检查远程主机连通与目录存在，通过才挂载；不通过则记录原因不挂载"
        >
          <Switch checkedChildren="开启" unCheckedChildren="关闭" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
