/** 命中记录：全量病毒检出清单（不依赖具体扫描） */

import { useCallback, useEffect, useState } from "react";
import { Button, Empty, Input, Table, Tag, message } from "antd";
import type { useVirus } from "@/hooks/useVirus";
import type { VirusFindingItem } from "@/types/manager/virus";
import { formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

type VirusApi = ReturnType<typeof useVirus>;

export default function FindingsTab({ virus }: { virus: VirusApi }) {
  const [rows, setRows] = useState<VirusFindingItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await virus.listFindings({
        page,
        size: 10,
        keyword: keyword.trim() || undefined,
      });
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(reportError(err, "读取命中记录失败"));
    } finally {
      setLoading(false);
    }
  }, [keyword, page, virus]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div>
      <div style={{ marginBottom: 8, display: "flex", gap: 8 }}>
        <Input
          style={{ width: 280 }}
          placeholder="按文件路径 / 签名过滤"
          value={keyword}
          allowClear
          onChange={(e) => setKeyword(e.target.value)}
          onPressEnter={() => {
            setPage(1);
            void load();
          }}
        />
        <Button
          onClick={() => {
            setPage(1);
            void load();
          }}
        >
          查询
        </Button>
      </div>
      <Table<VirusFindingItem>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        locale={{ emptyText: <Empty description="暂无命中记录" /> }}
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
            title: "文件",
            dataIndex: "path",
            ellipsis: true,
            render: (v: string) => (
              <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
            ),
          },
          { title: "签名", dataIndex: "signature", width: 240, ellipsis: true },
          {
            title: "来源",
            dataIndex: "source",
            width: 80,
            render: (v: string) =>
              v === "upload"
                ? "上传"
                : v === "schedule"
                  ? "定时"
                  : v === "startup"
                    ? "启动"
                    : "手动",
          },
          {
            title: "处置",
            dataIndex: "action",
            width: 90,
            render: (v: string) =>
              v === "quarantine" ? (
                <Tag color="red">已隔离</Tag>
              ) : (
                <Tag color="orange">仅记录</Tag>
              ),
          },
          { title: "扫描 ID", dataIndex: "scan_id", width: 80 },
          {
            title: "时间",
            dataIndex: "created",
            width: 160,
            render: (v: number) => formatDateTime(v),
          },
        ]}
      />
    </div>
  );
}
