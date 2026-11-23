/**
 * 系统设置 — 商店设置：安装向导端口默认值与应用版本列表展示数量。
 * 保存后立即生效：下一次打开安装向导按新默认值回填端口行，版本列表按新上限返回。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  InputNumber,
  Switch,
  Typography,
  message,
} from "antd";
import { SaveOutlined } from "@ant-design/icons";
import { getStoreSettings, saveStoreSettings } from "@/api/store_settings";
import { reportError } from "@/utils/error";

export default function StoreSettingsTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await getStoreSettings();
      form.setFieldsValue({
        default_create_upstream: data.default_create_upstream,
        default_create_backend_node: data.default_create_backend_node,
        default_open_firewall: data.default_open_firewall,
        max_version_tags: data.max_version_tags,
      });
    } catch (err) {
      message.error(reportError(err, "读取商店设置失败"));
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    void load();
  }, [load]);

  const save = useCallback(async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      const saved = await saveStoreSettings({
        default_create_upstream: !!values.default_create_upstream,
        default_create_backend_node: !!values.default_create_backend_node,
        default_open_firewall: !!values.default_open_firewall,
        max_version_tags: Number(values.max_version_tags),
      });
      form.setFieldsValue({
        default_create_upstream: saved.default_create_upstream,
        default_create_backend_node: saved.default_create_backend_node,
        default_open_firewall: saved.default_open_firewall,
        max_version_tags: saved.max_version_tags,
      });
      message.success("商店设置已保存");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  return (
    <Card loading={loading} title="商店设置">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="这些默认值只影响安装向导打开时的初始勾选；用户仍可在安装前逐端口调整。版本展示数量由服务端统一收敛，避免列表过长挑错版本。"
      />
      <Form
        form={form}
        layout="horizontal"
        labelCol={{ span: 6 }}
        wrapperCol={{ span: 14 }}
      >
        <Form.Item
          label="默认创建上游"
          name="default_create_upstream"
          valuePropName="checked"
          tooltip="安装向导「端口」区每一行的「创建上游」默认勾选状态；上游与后端节点是两个独立资产"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          label="默认创建后端节点"
          name="default_create_backend_node"
          valuePropName="checked"
          tooltip="安装向导「端口」区每一行的「创建后端节点」默认勾选状态；节点可被多个上游复用"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          label="默认放开防火墙"
          name="default_open_firewall"
          valuePropName="checked"
          tooltip="安装向导「端口」区每一行的「同步开放防火墙」默认勾选状态"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          label="版本显示数量"
          name="max_version_tags"
          rules={[
            { required: true, message: "请填写应用版本最多展示数量" },
            {
              type: "number",
              min: 1,
              max: 10,
              message: "数量需在 1-10 之间（默认 3）",
            },
          ]}
          extra={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              安装向导版本下拉最多展示多少个 tag，默认 3 个，最多 10 个
            </Typography.Text>
          }
        >
          <InputNumber min={1} max={10} style={{ width: 160 }} />
        </Form.Item>
        <Form.Item wrapperCol={{ offset: 6, span: 14 }}>
          <Button
            type="primary"
            icon={<SaveOutlined />}
            loading={saving}
            onClick={() => void save()}
          >
            保存
          </Button>
        </Form.Item>
      </Form>
    </Card>
  );
}
