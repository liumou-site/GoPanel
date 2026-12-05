/**
 * 商店设置标签页：安装向导端口默认值、应用版本列表展示数量，以及
 * Docker Hub 镜像 tag 取数的优先方式（面板加速站点 / 直连）。
 * 保存后立即生效：下一次打开安装向导按新默认值回填端口行，版本列表按新上限
 * 返回，缓存的 tag 结果同时失效（优先方式变了要按新链路重新取数）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Divider,
  Form,
  InputNumber,
  Select,
  Switch,
  Typography,
  message,
} from "antd";
import { SaveOutlined } from "@ant-design/icons";
import { getStoreSettings, saveStoreSettings } from "@/api/store_settings";
import { reportError } from "@/utils/error";

/** Docker Hub tag 取数优先方式（与后端 hub_tag_priority 取值一一对应） */
const HUB_TAG_PRIORITY_OPTIONS = [
  {
    value: "mirror_first",
    label: "加速站点优先（默认）",
  },
  {
    value: "direct_first",
    label: "直连优先",
  },
  {
    value: "mirror_only",
    label: "仅加速站点",
  },
];

/** 归一化优先方式：未知值按默认（加速站点优先），避免旧配置回显成空白 */
function normalizePriority(value?: string) {
  const known = HUB_TAG_PRIORITY_OPTIONS.some((opt) => opt.value === value);
  return known ? (value as string) : "mirror_first";
}

export default function StoreSettingsPanel() {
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
        hub_tag_priority: normalizePriority(data.hub_tag_priority),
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
        hub_tag_priority: normalizePriority(values.hub_tag_priority),
      });
      form.setFieldsValue({
        default_create_upstream: saved.default_create_upstream,
        default_create_backend_node: saved.default_create_backend_node,
        default_open_firewall: saved.default_open_firewall,
        max_version_tags: saved.max_version_tags,
        hub_tag_priority: normalizePriority(saved.hub_tag_priority),
      });
      message.success("商店设置已保存");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [form]);

  return (
    <Card loading={loading} title="安装默认值与版本展示">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="这些默认值只影响安装向导打开时的初始勾选；用户仍可在安装前逐端口调整。版本展示数量由服务端统一收敛，避免列表过长挑错版本。Docker Hub 的版本 tag 默认经面板加速站点查询（国内直连会超时）。"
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
        <Divider titlePlacement="start" plain>
          Docker Hub 版本取数
        </Divider>
        <Form.Item
          label="优先方式"
          name="hub_tag_priority"
          rules={[
            { required: true, message: "请选择 Docker Hub tag 取数优先方式" },
          ]}
          extra={
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              加速站点取「容器管理 →
              镜像加速」里的面板镜像池配置；未配置时自动选用该页加速源列表中的可用站点。仅影响
              Docker Hub 的 tag 查询，CNB 等国内仓库始终直连。
            </Typography.Text>
          }
        >
          <Select
            style={{ width: 260 }}
            options={HUB_TAG_PRIORITY_OPTIONS}
            placeholder="加速站点优先（默认）"
          />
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
