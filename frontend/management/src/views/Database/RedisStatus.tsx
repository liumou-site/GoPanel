/** Redis 运行状态：关键指标展示 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Descriptions, Space, Spin, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getRedisStatus } from "@/api/database_nosql";
import type { RedisStatusView } from "@/types/database/response_engines";

const ITEM_ORDER: { key: keyof RedisStatusView; label: string }[] = [
  { key: "tcp_port", label: "端口" },
  { key: "uptime_in_days", label: "运行天数" },
  { key: "connected_clients", label: "当前客户端连接数" },
  { key: "used_memory", label: "已用内存(字节)" },
  { key: "used_memory_rss", label: "RSS 内存(字节)" },
  { key: "used_memory_peak", label: "历史峰值内存(字节)" },
  { key: "mem_fragmentation_ratio", label: "内存碎片率" },
  { key: "total_connections_received", label: "累计接收连接" },
  { key: "total_commands_processed", label: "累计处理命令" },
  { key: "instantaneous_ops_per_sec", label: "每秒操作数" },
  { key: "keyspace_hits", label: "键命中" },
  { key: "keyspace_misses", label: "键未命中" },
];

function fmtBytes(v: string): string {
  const n = Number(v);
  if (!Number.isFinite(n) || n <= 0) return v;
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let x = n;
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024;
    i += 1;
  }
  return `${x.toFixed(2)} ${units[i]}`;
}

export default function RedisStatus({ instance }: { instance: string }) {
  const [data, setData] = useState<RedisStatusView | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setData(await getRedisStatus(instance));
    } catch (err) {
      message.error(reportError(err, "加载状态失败"));
    } finally {
      setLoading(false);
    }
  }, [instance]);

  useEffect(() => {
    load();
  }, [load]);

  if (loading && !data) return <Spin style={{ margin: 40 }} />;

  const items = data
    ? ITEM_ORDER.map(({ key, label }) => {
        let v = data[key] ?? "-";
        if (
          key === "used_memory" ||
          key === "used_memory_rss" ||
          key === "used_memory_peak"
        ) {
          v = fmtBytes(v);
        }
        return { key, label, children: <code>{v}</code> };
      })
    : [];

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
      </Space>
      <Descriptions
        title={`Redis 状态 - ${instance}`}
        size="small"
        bordered
        column={{ xs: 1, sm: 2, md: 3 }}
        items={items}
      />
    </div>
  );
}
