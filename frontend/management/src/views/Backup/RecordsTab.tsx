/**
 * 备份记录页签：筛选 + 表格 + 下载 / 恢复 / 删除操作。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Input, Popconfirm, Select, Space, Table, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DownloadOutlined, UndoOutlined } from "@ant-design/icons";
import { reportError, taskFailureMessage } from "@/utils/error";
import {
  createRecordDownloadTask,
  deleteBackupRecord,
  getBackupAccounts,
  getBackupPlans,
  getBackupRecords,
  type RecordQuery,
} from "@/api/backup";
import { downloadTaskArtifact } from "@/api/task";
import { waitTaskTerminal } from "@/utils/taskFollow";
import type {
  BackupAccount,
  BackupPlan,
  BackupRecordView,
} from "@/types/backup/response";
import { RecordStatusTag, TargetTag, fmtTime, humanSize } from "./backupCommon";
import RestoreModal from "./RestoreModal";

interface RecordsTabProps {
  refreshKey: number;
  preselect?: { targetType?: string; keyword?: string };
  onChanged: () => void;
}

export default function RecordsTab({
  refreshKey,
  preselect,
  onChanged,
}: RecordsTabProps) {
  const [rows, setRows] = useState<BackupRecordView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [accounts, setAccounts] = useState<BackupAccount[]>([]);
  const [plans, setPlans] = useState<BackupPlan[]>([]);
  const [restoreTarget, setRestoreTarget] = useState<BackupRecordView | null>(
    null,
  );
  const [downloadingId, setDownloadingId] = useState<number | null>(null);
  const [filters, setFilters] = useState<RecordQuery>({
    target_type: preselect?.targetType,
    keyword: preselect?.keyword,
  });

  const load = useCallback(
    async (override?: RecordQuery) => {
      const query = { ...filters, ...override, page, size: 20 };
      setLoading(true);
      try {
        const data = await getBackupRecords(query);
        setRows(data.items || []);
        setTotal(data.total || 0);
      } catch (err) {
        reportError(err, "查询备份记录");
      } finally {
        setLoading(false);
      }
    },
    [filters, page],
  );

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  useEffect(() => {
    void getBackupAccounts()
      .then(setAccounts)
      .catch((err) => reportError(err, "查询备份账号"));
    void getBackupPlans()
      .then(setPlans)
      .catch((err) => reportError(err, "查询备份计划"));
  }, [refreshKey]);

  const handleDelete = async (record: BackupRecordView) => {
    try {
      await deleteBackupRecord(record.id);
      message.success("记录与备份对象已删除");
      void load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除备份记录"));
    }
  };

  /** 下载备份包：创建后台下载任务（远端包先拉回本地），成功后自动下载产物 */
  const handleDownload = async (record: BackupRecordView) => {
    setDownloadingId(record.id);
    try {
      const { task_id } = await createRecordDownloadTask(record.id);
      const task = await waitTaskTerminal(task_id);
      if (task.status !== "success") {
        message.error(taskFailureMessage(task));
        return;
      }
      await downloadTaskArtifact(task.id);
      message.success("备份包已开始下载");
    } catch (err) {
      message.error(reportError(err, "下载备份包失败"));
    } finally {
      setDownloadingId(null);
    }
  };

  const columns: ColumnsType<BackupRecordView> = [
    {
      title: "目标",
      dataIndex: "target_name",
      ellipsis: true,
      render: (v: string, record) => (
        <Space size={4}>
          <TargetTag type={record.target_type} />
          <span>{v}</span>
        </Space>
      ),
    },
    { title: "文件名", dataIndex: "file_name", ellipsis: true },
    {
      title: "大小",
      dataIndex: "size",
      width: 90,
      align: "right",
      render: (v: number) => (v > 0 ? humanSize(v) : "—"),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 90,
      render: (_: string, record) => <RecordStatusTag record={record} />,
    },
    {
      title: "触发",
      dataIndex: "trigger",
      width: 70,
      render: (v: string) => (v === "plan" ? "计划" : "手工"),
    },
    {
      title: "账号",
      dataIndex: "account_name",
      width: 110,
      render: (v: string, record) => v || (record.account_ids ? "多账号" : "—"),
    },
    {
      title: "创建时间",
      dataIndex: "created",
      width: 165,
      render: (v: number) => fmtTime(v),
    },
    {
      title: "操作",
      key: "actions",
      width: 150,
      render: (_, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<DownloadOutlined />}
            disabled={record.status !== "success"}
            loading={downloadingId === record.id}
            onClick={() => void handleDownload(record)}
          >
            下载
          </Button>
          <Button
            type="link"
            size="small"
            icon={<UndoOutlined />}
            disabled={record.status !== "success"}
            onClick={() => setRestoreTarget(record)}
          >
            恢复
          </Button>
          <Popconfirm
            title="删除该备份记录？"
            description="将同时删除本地与远端备份对象"
            onConfirm={() => void handleDelete(record)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Space wrap style={{ marginBottom: 12 }}>
        <Select
          placeholder="类型"
          style={{ width: 110 }}
          allowClear
          value={filters.target_type}
          onChange={(v) => setFilters((f) => ({ ...f, target_type: v }))}
          options={[
            { value: "app", label: "应用" },
            { value: "database", label: "数据库" },
            { value: "directory", label: "目录" },
          ]}
        />
        <Select
          placeholder="状态"
          style={{ width: 100 }}
          allowClear
          value={filters.status}
          onChange={(v) => setFilters((f) => ({ ...f, status: v }))}
          options={[
            { value: "success", label: "成功" },
            { value: "failed", label: "失败" },
            { value: "running", label: "执行中" },
            { value: "waiting", label: "等待" },
          ]}
        />
        <Select
          placeholder="账号"
          style={{ width: 140 }}
          allowClear
          value={filters.account_id}
          onChange={(v) => setFilters((f) => ({ ...f, account_id: v }))}
          options={accounts.map((a) => ({ value: a.id, label: a.name }))}
        />
        <Select
          placeholder="计划"
          style={{ width: 140 }}
          allowClear
          value={filters.plan_id}
          onChange={(v) => setFilters((f) => ({ ...f, plan_id: v }))}
          options={plans.map((p) => ({ value: p.id, label: p.name }))}
        />
        <Input.Search
          placeholder="目标 / 文件名"
          style={{ width: 220 }}
          allowClear
          defaultValue={preselect?.keyword}
          onSearch={(v) => setFilters((f) => ({ ...f, keyword: v }))}
        />
        <Button onClick={() => setFilters({})}>重置</Button>
      </Space>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={{
          current: page,
          pageSize: 20,
          total,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (p) => setPage(p),
        }}
      />
      <RestoreModal
        record={restoreTarget}
        onClose={() => setRestoreTarget(null)}
        onDone={() => {
          void load();
          onChanged();
        }}
      />
    </div>
  );
}
