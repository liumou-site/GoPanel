/**
 * 系统设置 — API 密钥
 * 开启后外部程序可用 X-API-Key 头调用面板已登录接口；
 * 每个 Key 必须绑定 IP 白名单（IP 或 CIDR 列表，禁止「任意地址」），
 * 新建 Key 时白名单默认填入当前客户端 IP。
 */
import { Alert, Button, Card, Form, Input, Space, Switch } from "antd";
import { CopyOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  createApiKey,
  deleteApiKey,
  getApiKeyState,
  rotateApiKey,
  setApiKeyEnabled,
  updateApiKey,
} from "@/api/api_key";
import type {
  ApiKeyItem,
  ApiKeyPermission,
  ApiKeyScopeOption,
} from "@/types/manager/settings/apikey";
import { appModal } from "@/utils/themeModal";
import { reportError } from "@/utils/error";
import { copyToClipboard } from "@/utils/clipboard";
import ApiKeyFormModal, { type ApiKeyFormValues } from "./ApiKeyFormModal";
import ApiKeyTable from "./ApiKeyTable";

export default function ApiKeyTab() {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [enabled, setEnabled] = useState(false);
  const [clientIp, setClientIp] = useState("");
  const [keys, setKeys] = useState<ApiKeyItem[]>([]);
  const [catalog, setCatalog] = useState<ApiKeyScopeOption[]>([]);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<ApiKeyItem | null>(null);
  const [createdKey, setCreatedKey] = useState<string>("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const state = await getApiKeyState();
      setEnabled(state.enabled);
      setClientIp(state.client_ip || "");
      setKeys(state.keys || []);
      setCatalog(state.catalog || []);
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
      permissions: [],
      enabled: true,
      expiresDays: 0,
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
        permissions: item.permissions || [],
        enabled: item.enabled,
        expiresDays: item.expires_at
          ? Math.max(
              0,
              Math.ceil((item.expires_at - Date.now() / 1000) / 86400),
            )
          : 0,
      });
      setModalOpen(true);
    },
    [form],
  );

  const submit = useCallback(async () => {
    const values: ApiKeyFormValues = await form.validateFields();
    setSaving(true);
    try {
      const expiresAt =
        values.expiresDays && values.expiresDays > 0
          ? Math.floor(Date.now() / 1000) + values.expiresDays * 86400
          : 0;
      const payload = {
        name: values.name,
        remark: values.remark || "",
        whitelist: values.whitelist || [],
        permissions: (values.permissions || []) as ApiKeyPermission[],
        expires_at: expiresAt,
      };
      if (editing) {
        await updateApiKey(editing.id, { ...payload, enabled: values.enabled });
        message.success("已保存");
      } else {
        const created = await createApiKey(payload);
        setCreatedKey(created?.key || "");
        message.success("已创建，密钥仅本次显示");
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

  const rotate = useCallback(
    async (item: ApiKeyItem) => {
      try {
        const rotated = await rotateApiKey(item.id);
        setCreatedKey(rotated?.key || "");
        message.success("密钥已轮换，旧密钥立即失效，新密钥仅本次显示");
        await load();
      } catch (err) {
        message.error(reportError(err, "轮换失败"));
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
        title="外部程序以请求头 X-API-Key: <密钥> 调用面板接口。Key 仅具备所选业务权限，并与创建人当前角色权限取交集；不能访问用户信息、系统设置、API Key 管理、备份升级等管理能力。每个 Key 必须绑定 IP 白名单：支持填写 IP 或 CIDR 网段列表，不允许配置「任意地址」（0.0.0.0/0、::/0），请求来源 IP 不在白名单内将被拒绝。"
      />
      {createdKey ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title="新 API Key 仅显示一次，请立即复制保存"
          description={
            <Space.Compact style={{ width: "100%" }}>
              <Input
                readOnly
                value={createdKey}
                style={{ fontFamily: "monospace" }}
              />
              <Button
                icon={<CopyOutlined />}
                onClick={() => copyKey(createdKey)}
              >
                复制
              </Button>
            </Space.Compact>
          }
          closable
          onClose={() => setCreatedKey("")}
        />
      ) : null}
      <ApiKeyTable
        keys={keys}
        loading={loading}
        onEdit={openEdit}
        onRemove={remove}
        onRotate={rotate}
        onCopy={copyKey}
      />
      <ApiKeyFormModal
        form={form}
        open={modalOpen}
        editing={editing}
        saving={saving}
        clientIp={clientIp}
        catalog={catalog}
        onCancel={() => setModalOpen(false)}
        onOk={submit}
      />
    </Card>
  );
}
