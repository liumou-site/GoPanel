/**
 * 备份账号页签：账号卡片网格（LOCAL 内置置顶）、连通性测试、启停、删除。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Empty,
  Popconfirm,
  Space,
  Switch,
  Tag,
  Tooltip,
  message,
} from "antd";
import { ApiOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import { reportError } from "@/utils/error";
import {
  deleteBackupAccount,
  enableAccountSwitch,
  getBackupAccounts,
  testBackupAccount,
} from "@/api/backup";
import type { BackupAccount } from "@/types/backup/response";
import AccountFormModal from "./AccountFormModal";
import "./backup.css";

interface AccountsTabProps {
  refreshKey: number;
  onChanged: () => void;
}

/** 连通性状态标签 */
function StatusTag({ account }: { account: BackupAccount }) {
  const map: Record<string, { color: string; text: string }> = {
    unknown: { color: "default", text: "未测试" },
    success: { color: "success", text: "连接正常" },
    failed: { color: "error", text: "连接失败" },
  };
  const view = map[account.status] || map.unknown;
  return (
    <Tooltip title={account.status_msg}>
      <Tag color={view.color}>{view.text}</Tag>
    </Tooltip>
  );
}

export default function AccountsTab({
  refreshKey,
  onChanged,
}: AccountsTabProps) {
  const [rows, setRows] = useState<BackupAccount[]>([]);
  const [loading, setLoading] = useState(false);
  const [testing, setTesting] = useState(0);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<BackupAccount | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getBackupAccounts());
    } catch (err) {
      reportError(err, "查询备份账号");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  const handleTest = async (account: BackupAccount) => {
    setTesting(account.id);
    try {
      const result = await testBackupAccount(account.id);
      if (result.ok) {
        message.success(result.message);
      } else {
        message.error(result.message);
      }
      void load();
    } catch (err) {
      message.error(reportError(err, "测试连通性"));
    } finally {
      setTesting(0);
    }
  };

  const handleDelete = async (account: BackupAccount) => {
    try {
      await deleteBackupAccount(account.id);
      message.success("账号已删除");
      void load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除备份账号"));
    }
  };

  const sorted = [...rows].sort((a, b) =>
    a.type === "LOCAL" ? -1 : b.type === "LOCAL" ? 1 : a.id - b.id,
  );

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => {
            setEditing(null);
            setFormOpen(true);
          }}
        >
          新增 S3 账号
        </Button>
      </Space>
      {sorted.length === 0 && !loading ? (
        <Empty description="暂无备份账号" />
      ) : (
        <div className="backup-account-grid">
          {sorted.map((account) => (
            <Card
              key={account.id}
              size="small"
              title={
                <Space size={6}>
                  <span>{account.name}</span>
                  <Tag color={account.type === "LOCAL" ? "green" : "geekblue"}>
                    {account.type === "LOCAL" ? "本地内置" : "S3 兼容"}
                  </Tag>
                  <StatusTag account={account} />
                </Space>
              }
              extra={
                <Space size={4}>
                  <Button
                    type="link"
                    size="small"
                    icon={<ApiOutlined />}
                    loading={testing === account.id}
                    onClick={() => void handleTest(account)}
                  >
                    测试
                  </Button>
                  {account.type !== "LOCAL" && (
                    <Button
                      type="link"
                      size="small"
                      icon={<EditOutlined />}
                      onClick={() => {
                        setEditing(account);
                        setFormOpen(true);
                      }}
                    >
                      编辑
                    </Button>
                  )}
                </Space>
              }
            >
              <div className="backup-account-meta">
                {account.type === "LOCAL" ? (
                  <span>本地目录：{account.root_path || "data/backup"}</span>
                ) : (
                  <>
                    <span>Endpoint：{account.endpoint || "—"}</span>
                    <span>
                      Bucket：{account.bucket || "—"}
                      {account.root_path ? ` / ${account.root_path}` : ""}
                    </span>
                  </>
                )}
              </div>
              <div className="backup-account-footer">
                <Space size={8}>
                  <Switch
                    size="small"
                    checked={account.enabled}
                    onChange={(v) =>
                      void enableAccountSwitch(account.id, v)
                        .then(() => {
                          void load();
                          onChanged();
                        })
                        .catch((err) =>
                          message.error(reportError(err, "切换账号状态")),
                        )
                    }
                  />
                  <span style={{ fontSize: 12, color: "var(--text-3)" }}>
                    {account.enabled ? "已启用" : "已停用"}
                  </span>
                </Space>
                {account.type === "LOCAL" ? (
                  <Tooltip title="内置本地账号不可删除">
                    <Button type="link" size="small" danger disabled>
                      删除
                    </Button>
                  </Tooltip>
                ) : (
                  <Popconfirm
                    title="删除该账号？"
                    onConfirm={() => void handleDelete(account)}
                  >
                    <Button type="link" size="small" danger>
                      删除
                    </Button>
                  </Popconfirm>
                )}
              </div>
            </Card>
          ))}
        </div>
      )}
      <AccountFormModal
        open={formOpen}
        account={editing}
        onClose={() => {
          setEditing(null);
          setFormOpen(false);
        }}
        onSaved={() => {
          void load();
          onChanged();
        }}
      />
    </div>
  );
}
