/**
 * 添加引擎弹窗：本机用户级（Kiri / Podman）与远程 tcp 引擎两种入口。
 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  Modal,
  Radio,
  Select,
  Space,
  Switch,
  Typography,
  message,
} from "antd";
import {
  addRemoteContainerEngine,
  addUserContainerEngine,
  listContainerEngineUsers,
  probeContainerEngine,
} from "@/api/container_engine";
import type {
  ContainerEngineKind,
  ContainerEngineProbe,
} from "@/types/manager/settings/container_engine";
import { ENGINE_LABELS, ENGINE_ORDER } from "./engineFilterOptions";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  onCancel: () => void;
  onAdded: () => void;
}

const LOCAL_KINDS: ContainerEngineKind[] = ["podman", "kiri"];

const kindOptions = (kinds: ContainerEngineKind[]) =>
  kinds.map((kind) => ({ value: kind, label: ENGINE_LABELS[kind] }));

export default function AddEngineModal({ open, onCancel, onAdded }: Props) {
  const [form] = Form.useForm();
  const mode = Form.useWatch("mode", form) ?? "local";
  const tlsEnabled = Form.useWatch("tls_enabled", form) ?? false;
  const [users, setUsers] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [probing, setProbing] = useState(false);
  const [probe, setProbe] = useState<ContainerEngineProbe | null>(null);

  useEffect(() => {
    listContainerEngineUsers()
      .then(setUsers)
      .catch(() => setUsers([]));
  }, []);

  useEffect(() => {
    if (open) {
      form.resetFields();
      form.setFieldsValue({ mode: "local", kind: "podman" });
      setProbe(null);
    }
  }, [open, form]);

  /** 表单扁平字段转为后端 TLS 配置；启用 TLS 时才提交 */
  const readTLS = (values: Record<string, unknown>) => {
    if (!values.tls_enabled) return undefined;
    const text = (key: string) => String(values[key] || "").trim();
    return {
      enabled: true,
      ca_file: text("ca_file") || undefined,
      cert_file: text("cert_file") || undefined,
      key_file: text("key_file") || undefined,
      server_name: text("server_name") || undefined,
      insecure_skip_verify: Boolean(values.insecure_skip_verify),
    };
  };

  const test = async () => {
    const endpoint = String(form.getFieldValue("endpoint") || "").trim();
    const kind = form.getFieldValue("kind");
    if (!endpoint) {
      message.warning("请先填写远程端点");
      return;
    }
    setProbing(true);
    try {
      setProbe(
        await probeContainerEngine({
          kind,
          endpoint,
          tls: readTLS(form.getFieldsValue()),
        }),
      );
    } catch (err) {
      message.error(reportError(err, "测试连接失败"));
    } finally {
      setProbing(false);
    }
  };

  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      if (values.mode === "local") {
        const result = await addUserContainerEngine({
          kind: values.kind,
          username: values.username,
        });
        message.success(
          result.initialized
            ? `已初始化并纳管 ${values.kind} 引擎（用户 ${values.username}）`
            : `已纳管 ${values.kind} 引擎（用户 ${values.username}）`,
        );
      } else {
        await addRemoteContainerEngine({
          label: values.label.trim(),
          kind: values.kind,
          endpoint: values.endpoint.trim(),
          tls: readTLS(values),
        });
        message.success("已纳管远程引擎");
      }
      onAdded();
      onCancel();
    } catch (err) {
      message.error(reportError(err, "添加引擎失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title="添加引擎"
      open={open}
      onCancel={onCancel}
      onOk={() => void submit()}
      okText="添加"
      confirmLoading={saving}
      destroyOnHidden
      width={560}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ mode: "local", kind: "podman" }}
      >
        <Form.Item name="mode" label="来源">
          <Radio.Group
            options={[
              { value: "local", label: "本机用户级引擎" },
              { value: "remote", label: "远程引擎" },
            ]}
          />
        </Form.Item>
        <Form.Item name="kind" label="引擎类型" rules={[{ required: true }]}>
          <Select
            options={kindOptions(mode === "local" ? LOCAL_KINDS : ENGINE_ORDER)}
          />
        </Form.Item>
        {mode === "local" ? (
          <>
            <Form.Item
              name="username"
              label="系统用户"
              rules={[{ required: true, message: "请选择已有系统用户" }]}
              extra="仅可选择宿主机已有用户；引擎未运行时面板会以该用户启动用户级服务后再纳管"
            >
              <Select
                showSearch
                placeholder="选择已有系统用户"
                options={users.map((user) => ({ value: user, label: user }))}
                optionFilterProp="label"
              />
            </Form.Item>
            <Typography.Paragraph type="secondary">
              端点由面板按用户推导：Kiri → ~/.kiri/run/docker.sock； Podman →
              /run/user/&lt;uid&gt;/podman/podman.sock
            </Typography.Paragraph>
          </>
        ) : (
          <>
            <Form.Item
              name="label"
              label="名称"
              rules={[{ required: true, message: "请填写引擎名称" }]}
            >
              <Input maxLength={32} placeholder="例如：机房 Docker" />
            </Form.Item>
            <Form.Item
              name="endpoint"
              label="引擎地址"
              rules={[
                { required: true, message: "请填写引擎地址" },
                {
                  pattern: /^tcp:\/\//,
                  message: "远程引擎仅支持 tcp://主机:端口",
                },
              ]}
              extra="仅支持 tcp://主机:端口；加密连接请开启下方 TLS"
            >
              <Input placeholder="tcp://10.0.0.2:2375" />
            </Form.Item>
            <Form.Item
              name="tls_enabled"
              label="启用 TLS / mTLS"
              valuePropName="checked"
              extra="证书文件必须位于面板所在宿主机；mTLS 需同时填写客户端证书与私钥"
            >
              <Switch />
            </Form.Item>
            {tlsEnabled && (
              <>
                <Form.Item
                  name="ca_file"
                  label="CA 证书路径"
                  extra="留空时使用系统根证书；勾选跳过校验时可留空"
                >
                  <Input placeholder="/opt/gopanel/data/tls/ca.pem" />
                </Form.Item>
                <Space size={12} style={{ width: "100%" }} align="start">
                  <Form.Item
                    name="cert_file"
                    label="客户端证书"
                    style={{ width: 240 }}
                  >
                    <Input placeholder="cert.pem 绝对路径" />
                  </Form.Item>
                  <Form.Item
                    name="key_file"
                    label="客户端私钥"
                    style={{ width: 240 }}
                  >
                    <Input placeholder="key.pem 绝对路径" />
                  </Form.Item>
                </Space>
                <Form.Item
                  name="server_name"
                  label="服务端名称（SNI）"
                  extra="证书 SAN 与端点主机不一致时填写"
                >
                  <Input placeholder="docker.example.com" />
                </Form.Item>
                <Form.Item
                  name="insecure_skip_verify"
                  label="跳过服务端证书校验"
                  valuePropName="checked"
                  extra="仅排障用；开启后无法防御中间人攻击"
                >
                  <Switch />
                </Form.Item>
              </>
            )}
            <Space>
              <Button loading={probing} onClick={() => void test()}>
                测试连接
              </Button>
              {probe ? (
                <Alert
                  type={probe.reachable ? "success" : "error"}
                  showIcon
                  message={
                    probe.reachable
                      ? `连接成功：${probe.kind || "未知引擎"} ${probe.version || ""}`
                      : `连接失败：${probe.message || "未知原因"}`
                  }
                />
              ) : null}
            </Space>
          </>
        )}
      </Form>
    </Modal>
  );
}
