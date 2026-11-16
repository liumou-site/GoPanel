/** AI 平台账户管理：连接状态、余额、验证与运维助手绑定 */
import { useCallback, useEffect, useState } from "react";
import { Card, Input, Select, Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import {
  deleteAiAccount,
  getAiAccounts,
  getAiPlatforms,
  refreshAiAccountStatus,
  refreshAllAiAccountStatus,
  saveAiAccount,
  setAiBinding,
  verifyAiAccount,
} from "@/api/aiAssets";
import type {
  AiAccount,
  AiAccountSave,
  AiPlatform,
  AiRefreshKind,
} from "@/types/aiAsset";
import { reportError } from "@/utils/error";
import AccountFormModal from "./AccountFormModal";
import AccountSummary from "./AccountSummary";
import { buildAccountColumns } from "./AccountColumns";
import type { AccountActionKey } from "./AccountColumns";
import "../AiPlatform/aiAsset.css";

export default function AiAccountPage() {
  const [rows, setRows] = useState<AiAccount[]>([]);
  const [platforms, setPlatforms] = useState<AiPlatform[]>([]);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [platformFilter, setPlatformFilter] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<AiAccount | null>(null);
  const [saving, setSaving] = useState(false);
  const [busy, setBusy] = useState("");

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getAiAccounts());
    } catch (err) {
      message.error(reportError(err, "加载 AI 平台账户失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  const loadPlatforms = useCallback(async () => {
    try {
      setPlatforms(await getAiPlatforms());
    } catch (err) {
      message.error(reportError(err, "加载 AI 平台失败"));
    }
  }, []);

  useEffect(() => {
    void loadPlatforms();
    void reload();
    // 进入页面自动拉取一次最新状态与余额；后端另有 5 分钟定时巡检
    refreshAllAiAccountStatus("all")
      .then(() => reload())
      .catch((err) => message.warning(reportError(err, "自动刷新状态失败")));
    // 前端每 60 秒回查巡检结果，不额外请求上游
    const timer = window.setInterval(() => void reload(), 60_000);
    return () => window.clearInterval(timer);
  }, [reload, loadPlatforms]);

  const handleSubmit = async (data: AiAccountSave) => {
    setSaving(true);
    try {
      await saveAiAccount(data);
      message.success("账户已保存，请执行连接验证后绑定使用");
      setFormOpen(false);
      setEditing(null);
      await reload();
    } catch (err) {
      message.error(reportError(err, "保存账户失败"));
    } finally {
      setSaving(false);
    }
  };

  const runAction = async (
    uuid: string,
    action: () => Promise<unknown>,
    success: string,
  ) => {
    setBusy(uuid);
    try {
      await action();
      message.success(success);
      await reload();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setBusy("");
    }
  };

  const handleAction = (row: AiAccount, key: AccountActionKey) => {
    const refresh = (kind: AiRefreshKind) =>
      refreshAiAccountStatus({ account_uuid: row.uuid, kind });
    if (key === "verify") {
      void runAction(row.uuid, () => verifyAiAccount(row.uuid), "连接验证完成");
    } else if (key === "health" || key === "quota") {
      void runAction(row.uuid, () => refresh(key), "状态已刷新");
    } else if (key === "bind") {
      void runAction(
        row.uuid,
        () => setAiBinding(row.uuid),
        "运维助手已切换为该账户",
      );
    } else if (key === "delete") {
      void runAction(row.uuid, () => deleteAiAccount(row.uuid), "账户已删除");
    }
  };

  const handleRefreshAll = async () => {
    setRefreshing(true);
    try {
      const summary = await refreshAllAiAccountStatus("all");
      message.success(`已刷新 ${summary.success}/${summary.total} 个账户`);
      await reload();
    } catch (err) {
      message.error(reportError(err, "批量刷新失败"));
    } finally {
      setRefreshing(false);
    }
  };

  const filtered = rows.filter((row) => {
    const hitKeyword =
      !keyword ||
      `${row.name} ${row.model} ${row.remark}`
        .toLowerCase()
        .includes(keyword.toLowerCase());
    return (
      hitKeyword && (!platformFilter || row.platform_uuid === platformFilter)
    );
  });

  const columns = buildAccountColumns({
    busy,
    onEdit: (row) => {
      setEditing(row);
      setFormOpen(true);
    },
    onAction: handleAction,
  });

  return (
    <div className="ai-asset-page">
      <PageTitle title="AI 平台账户" />
      <AccountSummary
        rows={rows}
        refreshing={refreshing}
        onCreate={() => {
          setEditing(null);
          setFormOpen(true);
        }}
        onRefreshAll={() => void handleRefreshAll()}
      />
      <Card size="small" variant="borderless">
        <div className="ai-asset-toolbar">
          <Input
            allowClear
            style={{ width: 220 }}
            placeholder="搜索账户 / 模型 / 备注"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
          />
          <Select
            allowClear
            style={{ width: 190 }}
            placeholder="按平台筛选"
            value={platformFilter || undefined}
            onChange={(value) => setPlatformFilter(value || "")}
            options={platforms.map((item) => ({
              label: item.name,
              value: item.uuid,
            }))}
          />
          <span className="ai-asset-muted">共 {filtered.length} 个账户</span>
        </div>
        <Table<AiAccount>
          rowKey="uuid"
          loading={loading}
          dataSource={filtered}
          columns={columns}
          pagination={false}
          size="middle"
        />
      </Card>
      <AccountFormModal
        open={formOpen}
        editing={editing}
        platforms={platforms}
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
