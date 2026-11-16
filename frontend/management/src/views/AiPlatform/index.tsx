/** AI 平台管理：内置与自定义平台的接口配置、模型清单与引用情况 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Input,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  message,
} from "antd";
import type { TableColumnsType } from "antd";
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import {
  deleteAiPlatform,
  getAiAccounts,
  getAiPlatforms,
  saveAiPlatform,
  syncAiPlatformModels,
} from "@/api/aiAssets";
import type { AiPlatform, AiPlatformSave } from "@/types/aiAsset";
import { reportError } from "@/utils/error";
import PlatformFormModal from "./PlatformFormModal";
import "./aiAsset.css";

const timeText = (value: number) =>
  value
    ? new Date(value * 1000).toLocaleString("zh-CN", { hour12: false })
    : "未同步";

export default function AiPlatformPage() {
  const [rows, setRows] = useState<AiPlatform[]>([]);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [builtinFilter, setBuiltinFilter] = useState<string>("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<AiPlatform | null>(null);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState("");

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getAiPlatforms());
    } catch (err) {
      message.error(reportError(err, "加载 AI 平台失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const handleSubmit = async (data: AiPlatformSave) => {
    setSaving(true);
    try {
      await saveAiPlatform(data);
      message.success("平台已保存");
      setFormOpen(false);
      setEditing(null);
      await reload();
    } catch (err) {
      message.error(reportError(err, "保存平台失败"));
    } finally {
      setSaving(false);
    }
  };

  const handleSync = async (row: AiPlatform) => {
    setSyncing(row.uuid);
    try {
      const accounts = await getAiAccounts({
        platform_uuid: row.uuid,
        verified_only: true,
      });
      if (!accounts.length) {
        message.warning(
          "请先为该平台创建账户并完成连接验证，再同步官方模型清单",
        );
        return;
      }
      const models = await syncAiPlatformModels(row.uuid, accounts[0].uuid);
      message.success(`已同步 ${models.length} 个模型`);
      await reload();
    } catch (err) {
      message.error(reportError(err, "同步模型清单失败"));
    } finally {
      setSyncing("");
    }
  };

  const filtered = rows.filter((row) => {
    const hitKeyword =
      !keyword ||
      `${row.name} ${row.key} ${row.base_url}`
        .toLowerCase()
        .includes(keyword.toLowerCase());
    const hitBuiltin =
      !builtinFilter ||
      (builtinFilter === "builtin" ? row.builtin : !row.builtin);
    return hitKeyword && hitBuiltin;
  });

  const columns: TableColumnsType<AiPlatform> = [
    {
      title: "平台",
      dataIndex: "name",
      render: (_: unknown, row) => (
        <Space orientation="vertical" size={0}>
          <Space size={6}>
            <strong>{row.name}</strong>
            {row.builtin && <Tag color="blue">内置</Tag>}
          </Space>
          <span className="ai-asset-muted ai-asset-mono">{row.key}</span>
        </Space>
      ),
    },
    {
      title: "服务地址",
      dataIndex: "base_url",
      ellipsis: true,
      render: (value: string) =>
        value || <span className="ai-asset-muted">由账户填写</span>,
    },
    {
      title: "注入变量",
      dataIndex: "env_key",
      render: (value: string) => (
        <span className="ai-asset-mono">{value || "-"}</span>
      ),
    },
    {
      title: "模型 / 账户",
      key: "counts",
      render: (_: unknown, row) => (
        <Space size={6}>
          {row.models?.length ? (
            <Tag color="geekblue">{row.models.length} 个模型</Tag>
          ) : (
            <Tag color="default">模型清单未同步</Tag>
          )}
          <Tag>{row.account_count} 个账户</Tag>
        </Space>
      ),
    },
    {
      title: "最近同步",
      dataIndex: "models_synced",
      render: (value: number) => (
        <span className="ai-asset-muted">{timeText(value)}</span>
      ),
    },
    {
      title: "操作",
      key: "actions",
      width: 220,
      render: (_: unknown, row) => (
        <Space size={2}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => {
              setEditing(row);
              setFormOpen(true);
            }}
          >
            编辑
          </Button>
          <Tooltip title="使用该平台已验证账户的密钥拉取官方模型清单">
            <Button
              type="link"
              size="small"
              icon={<SyncOutlined />}
              loading={syncing === row.uuid}
              onClick={() => void handleSync(row)}
            >
              同步
            </Button>
          </Tooltip>
          <Popconfirm
            title="删除该平台？"
            description="平台下仍有账户时无法删除"
            okText="删除"
            cancelText="取消"
            onConfirm={async () => {
              try {
                await deleteAiPlatform(row.uuid);
                message.success("平台已删除");
                await reload();
              } catch (err) {
                message.error(reportError(err, "删除平台失败"));
              }
            }}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div className="ai-asset-page">
      <PageTitle title="AI 平台" />
      <div className="ai-asset-hero">
        <h2>统一管理 AI 服务商接入配置</h2>
        <p>
          平台维护服务地址、模型清单与余额查询接口，账户只负责密钥与模型。内置常用服务商可直接编辑，
          也可新增自定义 OpenAI 兼容平台；安装 AI
          应用时会按平台的注入变量名自动写入密钥。
        </p>
        <div className="ai-asset-hero-actions">
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditing(null);
              setFormOpen(true);
            }}
          >
            新增平台
          </Button>
          <Button icon={<ReloadOutlined />} onClick={() => void reload()}>
            刷新列表
          </Button>
        </div>
      </div>
      <Card size="small" variant="borderless">
        <div className="ai-asset-toolbar">
          <Input
            allowClear
            style={{ width: 240 }}
            placeholder="搜索名称 / 标识 / 地址"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
          <Select
            allowClear
            style={{ width: 150 }}
            placeholder="平台来源"
            value={builtinFilter || undefined}
            onChange={(value) => setBuiltinFilter(value || "")}
            options={[
              { label: "内置平台", value: "builtin" },
              { label: "自定义平台", value: "custom" },
            ]}
          />
          <span className="ai-asset-muted">共 {filtered.length} 个平台</span>
        </div>
        <Table<AiPlatform>
          rowKey="uuid"
          loading={loading}
          dataSource={filtered}
          columns={columns}
          pagination={false}
          size="middle"
        />
      </Card>
      <PlatformFormModal
        open={formOpen}
        editing={editing}
        saving={saving}
        onCancel={() => {
          setFormOpen(false);
          setEditing(null);
        }}
        onSubmit={(data) => void handleSubmit(data)}
      />
    </div>
  );
}
