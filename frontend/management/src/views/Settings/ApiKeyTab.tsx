/**
 * 系统设置 — API 密钥
 * 开启后外部程序可用 X-API-Key 头调用面板已登录接口；
 * 每个 Key 必须绑定 IP 白名单（IP 或 CIDR 列表，禁止「任意地址」），
 * 新建 Key 时白名单默认填入当前客户端 IP。
 */
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
} from "antd";
import {
  CopyOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  createApiKey,
  deleteApiKey,
  getApiKeyState,
  setApiKeyEnabled,
  updateApiKey,
} from "@/api/api_key";
import type { ApiKeyItem } from "@/types/manager/settings/apikey";
import { appModal } from "@/utils/themeModal";
import { reportError } from "@/utils/error";
import { formatDate } from "@/utils/format";
import { copyToClipboard } from "@/utils/clipboard";
import ApiKeyFormModal, { type ApiKeyFormValues } from "./ApiKeyFormModal";

export default function ApiKeyTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [enabled, setEnabled] = useState(false);
  const [clientIp, setClientIp] = useState("");
  const [keys, setKeys] = useState<ApiKeyItem[]>([]);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<ApiKeyItem | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const state = await getApiKeyState();
      setEnabled(state.enabled);
      setClientIp(state.client_ip || "");
      setKeys(state.keys || []);
    } catch (err) {
      message.error(reportError(err, "读取 API Key 配置失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const toggleEnabled = useCallback(async (on: boolean) => {
    try {
      await setApiKeyEnabled(on);
      setEnabled(on);
      message.success(on ? "已开启 API Key 功能" : "已关闭，全部 Key 失效");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    }
  }, []);

  const openCreate = useCallback(() => {
    setEditing(null);
    // 默认使用当前客户端 IP 作为白名单初始值
    form.setFieldsValue({
      name: "",
      remark: "",
      whitelist: clientIp ? [clientIp] : [],
      enabled: true,
    });
    setModalOpen(true);
  }, [clientIp, form]);

  const openEdit = useCallback(
    (item: ApiKeyItem) => {
      setEditing(item);
      form.setFieldsValue({
        name: item.name,
        remark: item.remark,
        whitelist: item.whitelist || [],
        enabled: item.enabled,
      });
      setModalOpen(true);
    },
    [form],
  );

  const submit = useCallback(async () => {
    const values: ApiKeyFormValues = await form.validateFields();
    setSaving(true);
    try {
      const payload = {
        name: values.name,
        remark: values.remark || "",
        whitelist: values.whitelist || [],
      };
      if (editing) {
        await updateApiKey(editing.id, { ...payload, enabled: values.enabled });
        message.success("已保存");
      } else {
        await createApiKey(payload);
        message.success("已创建");
      }
      setModalOpen(false);
      await load();
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  }, [editing, form, load]);

  const remove = useCallback(
    async (item: ApiKeyItem) => {
      try {
        await deleteApiKey(item.id);
        message.success("已删除");
        await load();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load],
  );

  const copyKey = useCallback(async (value: string) => {
    // 走统一剪贴板工具：HTTP（非安全上下文）下 navigator.clipboard 不可用，
    // 由 copyToClipboard 降级到 textarea + execCommand，保证 http://IP:端口 环境可复制
    const ok = await copyToClipboard(value);
    if (ok) {
      message.success("已复制");
    } else {
      message.error("复制失败，请手动选择复制");
    }
  }, []);

  const columns = [
    { title: "名称", dataIndex: "name", width: 160 },
    {
      title: "密钥",
      dataIndex: "key",
      width: 320,
      render: (value: string) => (
        <Space.Compact style={{ width: "100%" }}>
          <Input readOnly value={value} style={{ fontFamily: "monospace" }} />
          <Button icon={<CopyOutlined />} onClick={() => copyKey(value)} />
        </Space.Compact>
      ),
    },
    {
      title: "IP 白名单",
      dataIndex: "whitelist",
      render: (list: string[]) =>
        (list || []).map((item) => <Tag key={item}>{item}</Tag>),
    },
    {
      title: "状态",
      dataIndex: "enabled",
      width: 90,
      render: (on: boolean) =>
        on ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>,
    },
    {
      title: "创建时间",
      dataIndex: "created_at",
      width: 120,
      render: (v: number) => formatDate(v),
    },
    {
      title: "操作",
      key: "action",
      width: 120,
      render: (_: unknown, record: ApiKeyItem) => (
        <Space>
          <Button
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="删除后使用该 Key 的调用将立即失效，确认删除？"
            onConfirm={() => remove(record)}
          >
            <Button size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Card size="small">
      <Space style={{ marginBottom: 12 }} wrap>
        <span>启用 API Key 功能：</span>
        <Switch
          checked={enabled}
          onChange={(on) => {
            if (!on) {
              appModal().confirm({
                title: "关闭 API Key 功能？",
                content:
                  "关闭后全部 Key 立即失效，依赖 Key 调用的程序将收到 401。",
                onOk: () => toggleEnabled(false),
              });
              return;
            }
            toggleEnabled(true);
          }}
        />
        <Button icon={<PlusOutlined />} type="primary" onClick={openCreate}>
          新建 Key
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load} loading={loading} />
      </Space>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="外部程序以请求头 X-API-Key: <密钥> 调用面板接口（等价于已登录管理员）。每个 Key 必须绑定 IP 白名单：支持填写 IP 或 CIDR 网段列表，不允许配置「任意地址」（0.0.0.0/0、::/0），请求来源 IP 不在白名单内将被拒绝。"
      />
      <Table
        rowKey="id"
        size="small"
        columns={columns}
        dataSource={keys}
        loading={loading}
        pagination={false}
        locale={{ emptyText: "暂无 API Key" }}
      />
      <ApiKeyFormModal
        form={form}
        open={modalOpen}
        editing={editing}
        saving={saving}
        clientIp={clientIp}
        onCancel={() => setModalOpen(false)}
        onOk={submit}
      />
    </Card>
  );
}
