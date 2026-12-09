/** Docker 镜像仓库新增 / 编辑弹窗 */
import { useEffect, useState } from "react";
import { Button, Flex, Form, Modal, Space, message } from "antd";
import {
  createDockerRegistry,
  testDockerRegistry,
  updateDockerRegistry,
} from "@/api/container_registry";
import type {
  DockerRegistryItem,
  DockerRegistryTestResult,
} from "@/types/container/registry";
import { reportError } from "@/utils/error";
import RegistryFormFields, {
  toRegistryInput,
  type FormValues,
} from "./RegistryFormFields";
import RegistryTestResultPanel from "./RegistryTestResultPanel";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  /** 编辑目标；null 表示新增 */
  target: DockerRegistryItem | null;
  onCancel: () => void;
  /** 保存成功后回调（关闭弹窗并刷新列表） */
  onDone: () => void;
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
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testResult, setTestResult] = useState<DockerRegistryTestResult | null>(
    null,
  );
  const passwordRequired = Boolean(auth) && (!editing || !target?.has_auth);

  /** 打开时初始化表单：编辑回填（密码不回填），新增给默认值 */
  useEffect(() => {
    if (!open) {
      return;
    }
    setTestResult(null);
    setTesting(false);
    setSaving(false);
    if (target) {
      form.setFieldsValue({
        name: target.name,
        url: target.url,
        protocol: target.protocol,
        auth: target.auth,
        username: target.username,
        password: "",
        engines: target.engines ?? [],
      });
    } else {
      form.setFieldsValue({
        name: "",
        url: "",
        protocol: "https",
        auth: false,
        username: "",
        password: "",
        engines: [],
      });
    }
  }, [open, target, form]);

  /** 连接测试：只校验连接相关字段，不要求填写名称，不写数据库。 */
  const testConnection = async () => {
    setTesting(true);
    try {
      const fields = auth
        ? ["url", "protocol", "auth", "username", "password"]
        : ["url", "protocol", "auth"];
      await form.validateFields(fields);
      const values = form.getFieldsValue();
      const result = await testDockerRegistry({
        ...toRegistryInput(values),
        ...(editing ? { id: target.id } : {}),
      });
      setTestResult(result);
    } catch (err) {
      if ((err as { errorFields?: unknown })?.errorFields) {
        return;
      }
      message.error(reportError(err, "测试镜像仓库连接失败"));
    } finally {
      setTesting(false);
    }
  };

  const submit = async () => {
    const values = await form.validateFields();
    const data = toRegistryInput(values);
    setSaving(true);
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
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={editing ? `编辑仓库：${target?.name || ""}` : "新增镜像仓库"}
      open={open}
      onCancel={onCancel}
      destroyOnHidden
      footer={
        <Flex justify="space-between" align="center">
          <Button loading={testing} onClick={testConnection}>
            测试连接
          </Button>
          <Space>
            <Button onClick={onCancel}>取消</Button>
            <Button type="primary" loading={saving} onClick={submit}>
              保存
            </Button>
          </Space>
        </Flex>
      }
    >
      <Form
        form={form}
        layout="vertical"
        onValuesChange={() => setTestResult(null)}
      >
        <RegistryFormFields
          auth={Boolean(auth)}
          editing={editing}
          passwordRequired={passwordRequired}
        />
        <Form.Item label="连接测试结果" className="registry-test-result-item">
          <RegistryTestResultPanel result={testResult} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
