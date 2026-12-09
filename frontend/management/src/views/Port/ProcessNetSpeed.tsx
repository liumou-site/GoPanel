/**
 * 进程实时网速卡片（端口监控页）
 *
 * 基于 ss 的逐连接字节计数差值，按 PID 聚合展示当前有流量的进程的
 * 上传 / 下载速度（仅 TCP；UDP 内核无逐套接字字节计数）。
 * 每 3 秒自动刷新；ss 不可用时给出提示。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Space,
  Table,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { ReloadOutlined } from "@ant-design/icons";
import { getPortNetSpeed } from "@/api/port";
import type { ProcessNetSpeed } from "@/types/port/response";
import { formatBytes } from "@/utils/format";
import { reportError } from "@/utils/error";

/** 轮询间隔（毫秒）：后端最小采样间隔 1.5 秒，前端 3 秒足够平滑 */
const REFRESH_INTERVAL = 3000;

/** 速度格式化：字节/秒 → 可读单位 */
function formatSpeed(bytesPerSecond?: number): string {
  if (!bytesPerSecond || bytesPerSecond <= 0) {
    return "0 B/s";
  }
  return `${formatBytes(bytesPerSecond)}/s`;
}

export default function ProcessNetSpeed() {
  const [list, setList] = useState<ProcessNetSpeed[]>([]);
  const [available, setAvailable] = useState(true);
  const [msg, setMsg] = useState("");
  const [intervalMs, setIntervalMs] = useState(0);
  const [loading, setLoading] = useState(false);
  const timerRef = useRef<number | null>(null);

  const load = useCallback(async (silent: boolean) => {
    if (!silent) setLoading(true);
    try {
      const res = await getPortNetSpeed();
      setList(res.list || []);
      setAvailable(res.available);
      setMsg(res.msg || "");
      setIntervalMs(res.interval_ms || 0);
    } catch (err) {
      // 静默轮询失败不打扰用户
      if (!silent) {
        message.error(reportError(err, "读取进程网速失败"));
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load(false);
    timerRef.current = window.setInterval(() => {
      if (!document.hidden) load(true);
    }, REFRESH_INTERVAL);
    return () => {
      if (timerRef.current !== null) {
        window.clearInterval(timerRef.current);
        timerRef.current = null;
      }
    };
  }, [load]);

  const columns: ColumnsType<ProcessNetSpeed> = [
    {
      title: "进程",
      dataIndex: "process",
      width: 200,
      render: (value: string) => (
        <Typography.Text className="pm-mono">{value}</Typography.Text>
      ),
    },
    { title: "PID", dataIndex: "pid", width: 100 },
    {
      title: "连接数",
      dataIndex: "conns",
      width: 100,
      render: (value: number) => (
        <Tooltip title="计入速率的有效 TCP 连接数">{value}</Tooltip>
      ),
    },
    {
      title: "下载速度",
      dataIndex: "down",
      width: 160,
      sorter: (a, b) => a.down - b.down,
      defaultSortOrder: "descend",
      render: (value: number) => (
        <Typography.Text type="secondary" className="pm-mono">
          ↓ {formatSpeed(value)}
        </Typography.Text>
      ),
    },
    {
      title: "上传速度",
      dataIndex: "up",
      width: 160,
      sorter: (a, b) => a.up - b.up,
      render: (value: number) => (
        <Typography.Text className="pm-mono">
          ↑ {formatSpeed(value)}
        </Typography.Text>
      ),
    },
  ];

  if (!available) {
    return (
      <Card size="small" title="进程网速（实时）" style={{ marginBottom: 16 }}>
        <Alert
          type="info"
          showIcon
          title="进程网速不可用"
          description={msg || "未检测到 ss 命令"}
        />
      </Card>
    );
  }

  return (
    <Card
      size="small"
      title="进程网速（实时）"
      style={{ marginBottom: 16 }}
      extra={
        <Space size={8}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            每 {REFRESH_INTERVAL / 1000} 秒刷新（采样间隔{" "}
            {Math.max(1, Math.round(intervalMs / 100) / 10)} 秒）
          </Typography.Text>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            onClick={() => load(false)}
            loading={loading}
          >
            刷新
          </Button>
        </Space>
      }
    >
      <Table<ProcessNetSpeed>
        rowKey="pid"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={list}
        pagination={{
          pageSize: 10,
          showSizeChanger: false,
          hideOnSinglePage: true,
        }}
        locale={{
          emptyText: "暂无有流量的进程（仅统计 TCP 连接；UDP 无法按进程计数）",
        }}
      />
    </Card>
  );
}
