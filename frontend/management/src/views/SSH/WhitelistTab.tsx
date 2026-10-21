/**
 * SSH 登录白名单标签页
 *
 * 基于 sshd_config 的 AllowUsers / DenyUsers：
 * - allow：仅名单内的系统账号可登录（推荐）
 * - deny：名单内的系统账号禁止登录
 * - off：清理名单
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Popconfirm,
  Radio,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, PlusOutlined, SaveOutlined } from "@ant-design/icons";
import { getSSHWhitelist, setSSHWhitelist } from "@/api/ssh";
import type { SSHEnvironment, SSHWhitelistMode } from "@/types/ssh/response";
import type { SSHWhitelistEntry } from "@/types/ssh/request";
import { reportError } from "@/utils/error";
import "./ssh.css";

interface Props {
  env: SSHEnvironment | null; /** SSH 运行环境信息（必填） */
  onChanged?: (
    action: "reload" | "restart",
  ) => void; /** 配置变更后回调（可选） */
}

interface EntryForm {
  user: string; /** 系统账号名 */
  from?: string; /** 限定来源地址（可选，空表示不限） */
}

export default function WhitelistTab({ env, onChanged }: Props) {
  const [mode, setMode] = useState<SSHWhitelistMode>("off");
  const [entries, setEntries] = useState<SSHWhitelistEntry[]>([]);
  const [system, setSystem] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<EntryForm>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getSSHWhitelist();
      setMode(res.mode || "off");
      setEntries(res.entries || []);
      setSystem(res.system || []);
    } catch (err) {
      message.error(reportError(err, "读取登录白名单失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const addEntry = async () => {
    let values: EntryForm;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    if (
      entries.some(
        (e) => e.user === values.user && (e.from || "") === (values.from || ""),
      )
    ) {
      message.warning("该规则已存在");
      return;
    }
    setEntries([...entries, { user: values.user, from: values.from || "" }]);
    form.resetFields();
  };

  const save = async () => {
    if (mode !== "off" && entries.length === 0) {
      message.warning("启用白名单时至少需要一条规则");
      return;
    }
    setSaving(true);
    try {
      await setSSHWhitelist(mode, entries);
      message.success(mode === "off" ? "已关闭登录白名单" : "登录白名单已保存");
      await load();
      onChanged?.("reload");
    } catch (err) {
      message.error(reportError(err, "保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<SSHWhitelistEntry> = [
    {
      title: "系统账号",
      dataIndex: "user",
      render: (value: string) => <Tag color="blue">{value}</Tag>,
    },
    {
      title: "限定来源",
      dataIndex: "from",
      render: (value: string) =>
        value ? (
          <Typography.Text className="ssh-mono">{value}</Typography.Text>
        ) : (
          <Typography.Text type="secondary">不限</Typography.Text>
        ),
    },
    {
      title: "操作",
      key: "action",
      width: 90,
      render: (_: unknown, record, index) => (
        <Button
          type="link"
          danger
          size="small"
          icon={<DeleteOutlined />}
          disabled={!env?.can_manage}
          onClick={() => setEntries(entries.filter((_, i) => i !== index))}
        >
          移除
        </Button>
      ),
    },
  ];

  const modeHint: Record<string, string> = {
    allow:
      "仅名单内的系统账号可以登录（其余账号一律拒绝），适合只用固定账号运维的场景",
    deny: "名单内的系统账号禁止登录（用于封禁已泄漏或不再使用的账号）",
    off: "不启用名单限制；保存后会清理 sshd_config 中的 AllowUsers / DenyUsers 指令",
  };

  return (
    <div>
      {mode === "allow" && (
        <Alert
          type="warning"
          showIcon
          className="ssh-alert"
          message="启用 AllowUsers 前请确认名单中包含你当前使用的账号"
          description="名单生效后，不在白名单中的账号（含 root、面板所用账号）将无法登录，请先确保有可用密钥与备用登录方式。"
        />
      )}
      <Card
        size="small"
        loading={loading}
        className="ssh-status-card"
        extra={
          <Space>
            <Popconfirm
              title="保存并重载 SSH 服务？"
              description="保存后自动重载 sshd 使配置生效"
              onConfirm={save}
              disabled={!env?.can_manage}
            >
              <Button
                type="primary"
                icon={<SaveOutlined />}
                loading={saving}
                disabled={!env?.can_manage}
              >
                保存
              </Button>
            </Popconfirm>
            <Button onClick={load} disabled={loading}>
              重置
            </Button>
          </Space>
        }
      >
        <Radio.Group
          value={mode}
          onChange={(e) => setMode(e.target.value)}
          disabled={!env?.can_manage}
          options={[
            { value: "off", label: "关闭" },
            { value: "allow", label: "仅允许名单内登录" },
            { value: "deny", label: "禁止名单内登录" },
          ]}
          optionType="button"
          style={{ marginBottom: 8 }}
        />
        <Typography.Paragraph type="secondary" style={{ marginBottom: 16 }}>
          {modeHint[mode]}
        </Typography.Paragraph>
        <Form form={form} layout="inline" style={{ marginBottom: 16 }}>
          <Form.Item
            name="user"
            rules={[{ required: true, message: "请选择账号" }]}
          >
            <Select
              showSearch
              placeholder="选择系统账号"
              style={{ width: 220 }}
              options={system.map((u) => ({ value: u, label: u }))}
              disabled={mode === "off" || !env?.can_manage}
            />
          </Form.Item>
          <Form.Item
            name="from"
            tooltip="可选，限定来源主机名 / IP / CIDR，留空表示不限来源"
          >
            <Input
              placeholder="限定来源，如 10.0.0.0/8"
              style={{ width: 220 }}
              disabled={mode === "off" || !env?.can_manage}
            />
          </Form.Item>
          <Form.Item>
            <Button
              icon={<PlusOutlined />}
              onClick={addEntry}
              disabled={mode === "off" || !env?.can_manage}
            >
              添加
            </Button>
          </Form.Item>
        </Form>
        <Table<SSHWhitelistEntry>
          rowKey={(record, index) =>
            `${record.user}@${record.from || ""}#${index}`
          }
          size="small"
          columns={columns}
          dataSource={mode === "off" ? [] : entries}
          pagination={{ pageSize: 20, hideOnSinglePage: true }}
        />
      </Card>
    </div>
  );
}
