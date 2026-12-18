/** 应用更新记录：手动更新、自动更新与 runner-go 部署触发的更新历史 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Input, Select, Space, Table, Tag } from "antd";
import type { TableProps } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { getStoreUpdateRecords } from "@/api/automation";
import type {
  StoreUpdateRecord,
  StoreUpdateRecordQuery,
} from "@/types/automation";
import { reportError } from "@/utils/error";

const triggerLabels: Record<string, string> = {
  manual: "手动更新",
  auto: "定时自动",
  batch: "批量更新",
  runner_deploy: "runner-go 部署",
};

const triggerColors: Record<string, string> = {
  manual: "blue",
  auto: "purple",
  batch: "cyan",
  runner_deploy: "orange",
};

const statusLabels: Record<string, string> = {
  running: "更新中",
  success: "成功",
  failed: "失败",
  canceled: "已取消",
};

const statusColors: Record<string, string> = {
  running: "processing",
  success: "success",
  failed: "error",
  canceled: "default",
};

function formatTs(ts?: number) {
  if (!ts) return "—";
  return new Date(ts * 1000).toLocaleString();
}

export default function UpdateRecordsPanel() {
  const [rows, setRows] = useState<StoreUpdateRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [trigger, setTrigger] = useState("");
  const [status, setStatus] = useState("");
  const [query, setQuery] = useState<StoreUpdateRecordQuery>({
    page: 1,
    size: 20,
  });

  const load = useCallback(async (nextQuery: StoreUpdateRecordQuery) => {
    setLoading(true);
    try {
      const data = await getStoreUpdateRecords(nextQuery);
      setRows(data.items || []);
      setTotal(data.total || 0);
      setQuery(nextQuery);
    } catch (err) {
      reportError(err, "读取应用更新记录失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load({ page: 1, size: 20 });
  }, [load]);

  const search = useCallback(() => {
    void load({
      keyword: keyword.trim() || undefined,
      trigger: trigger || undefined,
      status: status || undefined,
      page: 1,
      size: query.size || 20,
    });
  }, [keyword, trigger, status, query.size, load]);

  const columns: TableProps<StoreUpdateRecord>["columns"] = [
    {
      title: "应用",
      key: "app",
      width: 200,
      render: (_, row) => (
        <div>
          <div>{row.app_name || row.ident || "—"}</div>
          <div className="cell-sub">{row.ident || "—"}</div>
        </div>
      ),
    },
    {
      title: "版本变化",
      key: "version",
      width: 200,
      render: (_, row) => (
        <span>
          {row.from_version || "—"} → {row.to_version || "—"}
        </span>
      ),
    },
    {
      title: "类型",
      dataIndex: "app_type",
      width: 90,
      render: (value?: string) => value || "—",
    },
    {
      title: "触发来源",
      dataIndex: "trigger",
      width: 130,
      render: (value?: string) => (
        <Tag color={triggerColors[value || ""] || "default"}>
          {triggerLabels[value || ""] || value || "—"}
        </Tag>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 100,
      render: (value?: string) => (
        <Tag color={statusColors[value || ""] || "default"}>
          {statusLabels[value || ""] || value || "—"}
        </Tag>
      ),
    },
    {
      title: "操作人",
      dataIndex: "operator",
      width: 120,
      render: (value?: string) => value || "—",
    },
    {
      title: "开始时间",
      dataIndex: "started_at",
      width: 170,
      render: (value?: number) => formatTs(value),
    },
    {
      title: "结束时间",
      dataIndex: "finished_at",
      width: 170,
      render: (value?: number) => formatTs(value),
    },
    {
      title: "结果说明",
      dataIndex: "message",
      ellipsis: true,
      render: (value?: string) => value || "—",
    },
    {
      title: "任务 ID",
      dataIndex: "task_id",
      width: 160,
      ellipsis: true,
      render: (value?: string) => value || "—",
    },
  ];

  return (
    <Card title="应用更新记录">
      <Space wrap style={{ marginBottom: 16 }}>
        <Input
          allowClear
          style={{ width: 200 }}
          placeholder="应用名称 / 标识"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onPressEnter={() => search()}
        />
        <Select
          allowClear
          style={{ width: 160 }}
          placeholder="触发来源"
          value={trigger || undefined}
          onChange={(value) => setTrigger(value || "")}
          options={Object.entries(triggerLabels).map(([value, label]) => ({
            value,
            label,
          }))}
        />
        <Select
          allowClear
          style={{ width: 140 }}
          placeholder="状态"
          value={status || undefined}
          onChange={(value) => setStatus(value || "")}
          options={Object.entries(statusLabels).map(([value, label]) => ({
            value,
            label,
          }))}
        />
        <Button
          type="primary"
          icon={<SearchOutlined />}
          onClick={() => search()}
        >
          查询
        </Button>
        <Button icon={<ReloadOutlined />} onClick={() => void load(query)}>
          刷新
        </Button>
      </Space>
      <Table<StoreUpdateRecord>
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        scroll={{ x: "max-content" }}
        pagination={{
          current: query.page,
          pageSize: query.size,
          total,
          showSizeChanger: true,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (page, size) => void load({ ...query, page, size }),
        }}
        locale={{ emptyText: "暂无应用更新记录" }}
      />
    </Card>
  );
}
