/** WAF 审计日志：coraza（ModSecurity 并发格式）命中记录分页 */

import { Empty, Table, Tag, Tooltip, message } from "antd";
import { useCallback, useEffect, useState } from "react";
import { useWaf } from "@/hooks/useWaf";
import type { WafLogItem } from "@/types/manager/waf";
import { reportError } from "@/utils/error";

export default function LogsTab() {
  const waf = useWaf();
  const [rows, setRows] = useState<WafLogItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await waf.listLogs({ page, size: 10 });
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      message.error(reportError(err, "读取审计日志失败"));
    } finally {
      setLoading(false);
    }
  }, [waf, page]);

  useEffect(() => {
    void load();
  }, [load]);

  const actionTag = (a: string) =>
    a === "blocked" ? (
      <Tag color="red">已拦截</Tag>
    ) : (
      <Tag color="orange">已记录</Tag>
    );

  return (
    <div>
      <div style={{ color: "var(--text-2)", fontSize: 12, marginBottom: 12 }}>
        审计日志来自 data/waf/audit 目录（coraza
        并发审计格式）；仅「审计日志」开启且引擎加载后产生。
      </div>
      <Table<WafLogItem>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        locale={{
          emptyText: (
            <Empty description="暂无审计日志（开启审计并应用后产生）" />
          ),
        }}
        pagination={{
          current: page,
          pageSize: 10,
          total,
          showSizeChanger: false,
          onChange: setPage,
        }}
        columns={[
          { title: "时间", dataIndex: "time", width: 120 },
          {
            title: "客户端",
            dataIndex: "client_ip",
            width: 130,
            render: (v: string) => v || "-",
          },
          { title: "方法", dataIndex: "method", width: 70 },
          {
            title: "路径",
            dataIndex: "uri",
            ellipsis: true,
            render: (v: string) => (
              <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
            ),
          },
          { title: "状态", dataIndex: "status", width: 70 },
          {
            title: "处置",
            dataIndex: "action",
            width: 90,
            render: (v: string) => actionTag(v),
          },
          {
            title: "命中规则",
            dataIndex: "messages",
            render: (v: string[]) => (
              <span>
                {(v ?? []).map((m) => (
                  <Tooltip key={m} title={m}>
                    <Tag
                      color="purple"
                      style={{
                        maxWidth: 220,
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                      }}
                    >
                      {m}
                    </Tag>
                  </Tooltip>
                ))}
              </span>
            ),
          },
        ]}
      />
    </div>
  );
}
