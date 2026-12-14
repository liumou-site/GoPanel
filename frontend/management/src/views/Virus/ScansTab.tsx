/** 扫描记录：分页列表 + 详情（命中清单） */

import { useCallback, useEffect, useState } from "react";
import { Empty, Modal, Table, Tag, message } from "antd";
import type { useVirus } from "@/hooks/useVirus";
import type { VirusScanDetail, VirusScanItem } from "@/types/manager/virus";
import { formatBytes, formatDateTime } from "@/utils/format";
import { reportError } from "@/utils/error";

type VirusApi = ReturnType<typeof useVirus>;

const statusTag = (status: string) => {
  switch (status) {
    case "done":
      return <Tag color="green">完成</Tag>;
    case "running":
      return <Tag color="blue">扫描中</Tag>;
    case "pending":
      return <Tag color="default">排队中</Tag>;
    case "canceled":
      return <Tag color="orange">已取消</Tag>;
    default:
      return <Tag color="red">失败</Tag>;
  }
};

const sourceText = (source: string) => {
  switch (source) {
    case "schedule":
      return "定时";
    case "upload":
      return "上传";
    case "startup":
      return "启动";
    default:
      return "手动";
  }
};

export default function ScansTab({ virus }: { virus: VirusApi }) {
  const [rows, setRows] = useState<VirusScanItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [detail, setDetail] = useState<VirusScanDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await virus.listScans({ page, size: 10 });
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(reportError(err, "读取扫描记录失败"));
    } finally {
      setLoading(false);
    }
  }, [page, virus]);

  useEffect(() => {
    void load();
  }, [load]);

  const openDetail = useCallback(
    async (id: number) => {
      setDetailLoading(true);
      try {
        setDetail(await virus.scanDetail(id));
      } catch (err) {
        message.error(reportError(err, "读取扫描详情失败"));
      } finally {
        setDetailLoading(false);
      }
    },
    [virus],
  );

  return (
    <div>
      <Table<VirusScanItem>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        locale={{ emptyText: <Empty description="暂无扫描记录" /> }}
        onRow={(row) => ({ onClick: () => void openDetail(row.id) })}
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
            title: "目标",
            dataIndex: "target",
            ellipsis: true,
            render: (v: string) => (
              <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
            ),
          },
          {
            title: "来源",
            dataIndex: "source",
            width: 70,
            render: (v: string) => sourceText(v),
          },
          {
            title: "状态",
            dataIndex: "status",
            width: 90,
            render: (v: string) => statusTag(v),
          },
          { title: "文件", dataIndex: "files", width: 80 },
          {
            title: "命中",
            dataIndex: "infected",
            width: 70,
            render: (v: number) =>
              v > 0 ? <Tag color="red">{v}</Tag> : <span>{v}</span>,
          },
          { title: "跳过", dataIndex: "skipped", width: 70 },
          {
            title: "数据量",
            dataIndex: "bytes",
            width: 90,
            render: (v: number) => formatBytes(v),
          },
          {
            title: "开始时间",
            dataIndex: "started",
            width: 160,
            render: (v: number) => formatDateTime(v),
          },
          {
            title: "说明",
            dataIndex: "message",
            ellipsis: true,
            render: (v: string) => v || "-",
          },
        ]}
      />

      <Modal
        open={detail !== null}
        title="扫描详情"
        width={880}
        footer={null}
        loading={detailLoading}
        onCancel={() => setDetail(null)}
      >
        {detail && (
          <div>
            <div
              style={{ marginBottom: 8, fontSize: 12, color: "var(--text-2)" }}
            >
              目标：{detail.scan.target}
              <br />
              状态：{statusTag(detail.scan.status)} 文件 {detail.scan.files} ·
              命中 {detail.scan.infected} · 隔离 {detail.scan.quarantined} ·
              跳过 {detail.scan.skipped}
              <br />
              {detail.scan.message}
            </div>
            <Table
              rowKey="id"
              size="small"
              dataSource={detail.findings}
              pagination={false}
              locale={{ emptyText: <Empty description="本次扫描没有命中" /> }}
              columns={[
                {
                  title: "文件",
                  dataIndex: "path",
                  ellipsis: true,
                  render: (v: string) => (
                    <span style={{ fontFamily: "monospace", fontSize: 12 }}>
                      {v}
                    </span>
                  ),
                },
                { title: "签名", dataIndex: "signature", width: 220 },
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
                {
                  title: "命中时间",
                  dataIndex: "created",
                  width: 160,
                  render: (v: number) => formatDateTime(v),
                },
              ]}
            />
          </div>
        )}
      </Modal>
    </div>
  );
}
