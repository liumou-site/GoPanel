/** Redis 运行配置：timeout/maxclients/maxmemory + 改密 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Modal,
  Space,
  Spin,
  message,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  changeRedisPassword,
  getRedisConf,
  updateRedisConf,
} from "@/api/database_nosql";
import type { RedisConfView } from "@/types/database/response_engines";
import BackupPanel from "./BackupPanel";

export default function RedisConf({
  instance,
  instanceName,
}: {
  instance: string;
  instanceName: string;
}) {
  const [conf, setConf] = useState<RedisConfView | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [pwOpen, setPwOpen] = useState(false);
  const [pwSaving, setPwSaving] = useState(false);
  const [form] = Form.useForm();
  const [pwForm] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const c = await getRedisConf(instance);
      setConf(c);
      form.setFieldsValue({
        timeout: Number(c.timeout) || undefined,
        maxclients: Number(c.maxclients) || undefined,
        maxmemory: c.maxmemory,
      });
    } catch (err) {
      message.error(reportError(err, "加载配置失败"));
    } finally {
      setLoading(false);
    }
  }, [instance, form]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      await updateRedisConf({
        instance_uuid: instance,
        timeout: v.timeout != null ? String(v.timeout) : undefined,
        maxclients: v.maxclients != null ? String(v.maxclients) : undefined,
        maxmemory: v.maxmemory,
      });
      message.success("配置已更新");
      load();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "更新配置失败"));
    } finally {
      setSaving(false);
    }
  };

  const changePw = async () => {
    try {
      const v = await pwForm.validateFields();
      setPwSaving(true);
      await changeRedisPassword({
        instance_uuid: instance,
        value: v.password,
      });
      message.success("密码已修改，实例重启后生效");
      setPwOpen(false);
      pwForm.resetFields();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "修改密码失败"));
    } finally {
      setPwSaving(false);
    }
  };

  if (loading && !conf) return <Spin style={{ margin: 40 }} />;

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Button type="primary" loading={saving} onClick={save}>
          保存配置
        </Button>
        <BackupPanel type="redis" uuid={instance} instanceName={instanceName} />
        <Button onClick={() => setPwOpen(true)}>修改密码</Button>
      </Space>
      {conf && (
        <Descriptions
          size="small"
          bordered
          column={{ xs: 1, sm: 2 }}
          style={{ marginBottom: 24 }}
          items={[
            { key: "name", label: "实例", children: conf.name },
            { key: "port", label: "端口", children: conf.port },
            {
              key: "container_name",
              label: "容器名",
              children: conf.container_name || "-",
            },
            {
              key: "requirepass",
              label: "密码保护",
              children: conf.requirepass === "yes" ? "已开启" : "未开启",
            },
          ]}
        />
      )}
      <Form form={form} layout="vertical" style={{ maxWidth: 480 }}>
        <Form.Item name="timeout" label="连接超时（秒）">
          <InputNumber min={0} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item name="maxclients" label="最大客户端连接数">
          <InputNumber min={1} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item name="maxmemory" label="最大内存（如 256mb / 1gb）">
          <Input placeholder="0 表示不限制" />
        </Form.Item>
      </Form>
      <Modal
        title={`修改密码 - ${instanceName}`}
        open={pwOpen}
        onCancel={() => setPwOpen(false)}
        onOk={changePw}
        confirmLoading={pwSaving}
        width={420}
        forceRender={false}
      >
        <Form form={pwForm} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item
            name="password"
            label="新密码"
            rules={[{ required: true, message: "请输入新密码" }]}
          >
            <PasswordField />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
