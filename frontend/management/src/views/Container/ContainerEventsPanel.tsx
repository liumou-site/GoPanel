/** 引擎最近事件：die / oom / health_status / 网络变更等运行态轨迹 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Card, Space, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import { getContainerEvents } from "@/api/container";
import type { ContainerEngineEvent } from "@/types/container/events";
import { reportError } from "@/utils/error";
import { useContainerCapabilities } from "./useContainerCapabilities";

const ACTION_COLOR: Record<string, string> = {
  start: "green",
  restart: "blue",
  stop: "orange",
  die: "red",
  oom: "red",
  kill: "red",
  "health_status: unhealthy": "red",
  "health_status: healthy": "green",
  "health_status: starting": "gold",
  create: "default",
  destroy: "default",
};

function eventText(event: ContainerEngineEvent): string {
  const health = event.attributes?.health_status;
  if (event.action.startsWith("health_status") && health) {
    return `健康状态：${health}`;
  }
  if (event.action === "oom") return "内存不足，被内核终止";
  const name = event.attributes?.["image"] || event.attributes?.["name"] || "";
  return name;
}

export default function ContainerEventsPanel({ engine }: { engine?: string }) {
  const capabilities = useContainerCapabilities(engine);
  const [events, setEvents] = useState<ContainerEngineEvent[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const engineMatches = !engine || capabilities.caps?.kind === engine;

  const load = useCallback(async () => {
    // 能力矩阵未返回前不发起请求：默认引擎可能是 LXC，直接请求会得到一个
    // “不支持”错误，既污染页面也浪费一次 4 秒事件窗口。切换引擎时旧矩阵
    // 仍在 state 中，必须同时校验 kind，避免把上一引擎的能力用到新引擎上。
    if (!capabilities.caps || capabilities.loading || !engineMatches) return;
    if (!capabilities.can("container.events")) return;
    setLoading(true);
    setError("");
    try {
      setEvents(await getContainerEvents({ engine, limit: 30 }));
    } catch (err) {
      setError(reportError(err, "读取引擎事件失败"));
    } finally {
      setLoading(false);
    }
  }, [engine, capabilities, engineMatches]);

  useEffect(() => {
    void load();
  }, [load]);

  if (
    capabilities.caps &&
    (!engineMatches || !capabilities.can("container.events"))
  ) {
    return null;
  }

  const columns: ColumnsType<ContainerEngineEvent> = [
    {
      title: "时间",
      dataIndex: "time",
      width: 150,
      render: (v: number) =>
        v ? new Date(v * 1000).toLocaleString("zh-CN", { hour12: false }) : "-",
    },
    {
      title: "类型",
      dataIndex: "type",
      width: 90,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: "动作",
      dataIndex: "action",
      width: 160,
      render: (v: string) => (
        <Tag color={ACTION_COLOR[v] || "default"}>{v}</Tag>
      ),
    },
    {
      title: "对象",
      dataIndex: "actor_name",
      ellipsis: true,
      render: (v: string, r) => (
        <Typography.Text copyable={!!r.actor_id}>
          {v || r.actor_id.slice(0, 12)}
        </Typography.Text>
      ),
    },
    {
      title: "说明",
      key: "detail",
      ellipsis: true,
      render: (_, r) => eventText(r) || "-",
    },
  ];

  return (
    <Card
      size="small"
      title="最近事件"
      extra={
        <Space size={8}>
          <Typography.Text type="secondary">最近 1 小时</Typography.Text>
          <Button
            size="small"
            type="text"
            icon={<ReloadOutlined />}
            loading={loading}
            onClick={() => void load()}
          >
            刷新
          </Button>
        </Space>
      }
    >
      {error ? (
        <Alert type="warning" showIcon message={error} />
      ) : (
        <Table
          size="small"
          rowKey={(r) => `${r.time_nano}-${r.actor_id}-${r.action}`}
          dataSource={events}
          columns={columns}
          loading={loading}
          pagination={false}
          locale={{ emptyText: "最近一小时没有引擎事件" }}
          scroll={{ y: 260 }}
        />
      )}
    </Card>
  );
}
