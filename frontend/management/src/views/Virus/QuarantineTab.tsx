/** 隔离区：被隔离文件的查看、还原与彻底删除 */

import { useCallback, useEffect, useState } from "react";
import { Button, Empty, Popconfirm, Table, Tag, message } from "antd";
import type { useVirus } from "@/hooks/useVirus";
import type { VirusQuarantineItem } from "@/types/manager/virus";
import { formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

type VirusApi = ReturnType<typeof useVirus>;

export default function QuarantineTab({ virus }: { virus: VirusApi }) {
  const [rows, setRows] = useState<VirusQuarantineItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await virus.listQuarantine({ page, size: 10 });
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(reportError(err, "读取隔离区失败"));
    } finally {
      setLoading(false);
    }
  }, [page, virus]);

  useEffect(() => {
    void load();
  }, [load]);

  const restore = useCallback(
    async (id: number) => {
      try {
        await virus.restore(id);
        message.success("已还原到原始路径");
        await Promise.all([load(), virus.load()]);
      } catch (err) {
        message.error(reportError(err, "还原失败"));
      }
    },
    [load, virus],
  );

  const remove = useCallback(
    async (id: number) => {
      try {
        await virus.remove(id);
        message.success("已从隔离区删除");
        await Promise.all([load(), virus.load()]);
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [load, virus],
  );

  return (
    <Table<VirusQuarantineItem>
      rowKey="id"
      size="small"
      loading={loading}
      dataSource={rows}
      locale={{ emptyText: <Empty description="隔离区为空" /> }}
      pagination={{
        current: page,
        pageSize: 10,
        total,
        showSizeChanger: false,
        onChange: setPage,
      }}
      columns={[
        { title: "ID", dataIndex: "id", width: 60 },
        {
          title: "原始路径",
          dataIndex: "original_path",
          ellipsis: true,
          render: (v: string) => (
            <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
          ),
        },
        { title: "签名", dataIndex: "signature", width: 200, ellipsis: true },
        {
          title: "大小",
          dataIndex: "size",
          width: 90,
          render: (v: number) => formatBytes(v),
        },
        {
          title: "状态",
          dataIndex: "status",
          width: 90,
          render: (v: string) =>
            v === "restored" ? (
              <Tag color="blue">已还原</Tag>
            ) : v === "deleted" ? (
              <Tag>已删除</Tag>
            ) : (
              <Tag color="red">隔离中</Tag>
            ),
        },
        {
          title: "隔离时间",
          dataIndex: "created",
          width: 160,
          render: (v: number) => formatDateTime(v),
        },
        {
          title: "操作",
          key: "ops",
          width: 140,
          render: (_: unknown, row: VirusQuarantineItem) => (
            <div style={{ display: "flex", gap: 4 }}>
              <Popconfirm
                title="确认还原"
                description="还原后该文件重新出现在原始路径，可能再次被扫描命中；请确认已了解风险。"
                okText="还原"
                cancelText="取消"
                onConfirm={() => void restore(row.id)}
              >
                <Button size="small" disabled={row.status !== "quarantined"}>
                  还原
                </Button>
              </Popconfirm>
              <Popconfirm
                title="确认彻底删除"
                description="文件将从磁盘移除，不可恢复。"
                okText="删除"
                okButtonProps={{ danger: true }}
                cancelText="取消"
                onConfirm={() => void remove(row.id)}
              >
                <Button size="small" danger disabled={row.status === "deleted"}>
                  删除
                </Button>
              </Popconfirm>
            </div>
          ),
        },
      ]}
    />
  );
}
