/**
 * 升级记录面板：下载 / 应用 / 回滚 / 看门狗自动回滚的审计留痕。
 *
 * 只读列表（分页、按时间倒序）：记录由升级动作自动写入，不可增删改；
 * 看门狗的自动回滚在面板下次启动时补写，因此刚回滚完可能需要稍后刷新。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Table, Tag, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import { getUpgradeRecords } from "@/api/upgrade";
import type { UpgradeRecord } from "@/types/upgrade/response";
import { formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

const ACTION_LABELS: Record<string, string> = {
  download: "下载升级包",
  apply: "应用升级",
  rollback: "手动回滚",
  watch_rollback: "自动回滚",
};

const ACTION_COLORS: Record<string, string> = {
  download: "blue",
  apply: "green",
  rollback: "orange",
  watch_rollback: "red",
};

const SOURCE_LABELS: Record<string, string> = {
  manual: "手动",
  auto: "闲时自动",
  cli: "命令行",
  node: "子节点",
  watchdog: "看门狗",
};

export default function UpgradeRecordPanel() {
  const [rows, setRows] = useState<UpgradeRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async (nextPage: number, nextSize: number) => {
    setLoading(true);
    try {
      const res = await getUpgradeRecords({ page: nextPage, size: nextSize });
      setRows(res.list ?? []);
      setTotal(res.total ?? 0);
      setPage(res.page ?? nextPage);
      setSize(res.size ?? nextSize);
    } catch (err) {
      message.error(reportError(err, "加载升级记录失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load(1, 10);
  }, [load]);

  const columns: ColumnsType<UpgradeRecord> = [
    {
      title: "时间",
      dataIndex: "created",
      width: 170,
      render: (ts: number) => (ts ? formatDateTime(ts * 1000) : "-"),
    },
    {
      title: "动作",
      dataIndex: "action",
      width: 110,
      render: (v: string) => (
        <Tag color={ACTION_COLORS[v] ?? "default"}>{ACTION_LABELS[v] ?? v}</Tag>
      ),
    },
    {
      title: "来源",
      dataIndex: "source",
      width: 90,
      render: (v: string) => SOURCE_LABELS[v] ?? (v || "-"),
    },
    {
      title: "通道",
      dataIndex: "channel",
      width: 80,
      render: (v: string) =>
        v === "stable" ? "稳定版" : v === "dev" ? "开发版" : v || "-",
    },
    {
      title: "版本",
      width: 170,
      render: (_, record) => {
        const from = record.from_version ? `v${record.from_version}` : "-";
        const to = record.to_version ? `v${record.to_version}` : "-";
        return from === to ? from : `${from} → ${to}`;
      },
    },
    {
      title: "结果",
      dataIndex: "success",
      width: 80,
      render: (ok: boolean) =>
        ok ? <Tag color="green">成功</Tag> : <Tag color="red">失败</Tag>,
    },
    { title: "说明", dataIndex: "message", ellipsis: true },
  ];

  return (
    <section className="upgrade-pane">
      <div className="upgrade-pane-head">
        <span className="upgrade-pane-title">升级记录</span>
        <Button
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => void load(page, size)}
        >
          刷新
        </Button>
      </div>
      <Table<UpgradeRecord>
        rowKey={(record) => record.id}
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        pagination={{
          current: page,
          pageSize: size,
          total,
          showSizeChanger: true,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (nextPage, nextSize) => void load(nextPage, nextSize),
        }}
        locale={{
          emptyText: "暂无升级记录（下载、应用、回滚等升级动作会自动留痕）",
        }}
      />
    </section>
  );
}
