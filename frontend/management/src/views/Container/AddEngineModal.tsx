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

  const test = async () => {
    const endpoint = String(form.getFieldValue("endpoint") || "").trim();
    const kind = form.getFieldValue("kind");
    if (!endpoint) {
      message.warning("请先填写远程端点");
      return;
    }
    setProbing(true);
    try {
      setProbe(await probeContainerEngine({ kind, endpoint }));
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
              extra="仅支持 tcp://主机:端口，面板不保存用户名密码"
            >
              <Input placeholder="tcp://10.0.0.2:2375" />
            </Form.Item>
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
