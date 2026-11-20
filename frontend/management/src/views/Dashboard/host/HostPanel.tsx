/**
 * 宿主机运行环境与实时性能面板（仪表盘首页）。
 *
 * 数据来源：
 *   - GET /api/system/overview 拉一次环境信息（静态字段，进程内基本不变）；
 *   - WS /api/system/metrics_stream 持续推送实时指标（默认 1 秒一帧），
 *     只走 WebSocket，断开自动重连，失败由状态标签明示（无轮询兜底）。
 *
 * 因此首次加载做一次阻塞 loading，之后不再整块 loading，避免刷新时页面闪烁。
 * 首页只展示汇总数据，端口明细请到「主机管理 → 端口监控」查看。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Card, Space, Button, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { ALL_NODES } from "@/api/client";
import { getHostOverview } from "@/api/system";
import { useNode } from "@/context/NodeContext";
import { useHostMetricsStream } from "@/hooks/useHostMetricsStream";
import type { HostEnvironment } from "@/types/system/response";
import { reportError } from "@/utils/error";
import EnvironmentCard from "./EnvironmentCard";
import LoadCard from "./LoadCard";
import ResourceCards from "./ResourceCards";
import DiskList from "./DiskList";
import NetworkCard from "./NetworkCard";
import PanelRuntimeCard from "./PanelRuntimeCard";
import TempCard from "./TempCard";
import GpuCard from "./GpuCard";
import "./host.css";

export default function HostPanel() {
  // 当前选中的节点（综合视图下为空 → 本机）
  const { current } = useNode();
  const nodeUuid = current?.uuid === ALL_NODES ? "" : (current?.uuid ?? "");
  const [env, setEnv] = useState<HostEnvironment | null>(null);
  // 环境信息采集时刻（Unix 毫秒）：给到时长的本地走秒做基准
  const [envSampledAt, setEnvSampledAt] = useState<number>(0);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string>("");

  // 实时指标走 WS 流（断开自动重连，失败由状态标签明示，可手动重连）；
  // 远程节点下 WS 被会话约束阻断时，hook 自动降级为 REST 轮询（degraded）
  const { metrics, status, degraded, reconnect } = useHostMetricsStream();

  const loadEnv = useCallback(async () => {
    setRefreshing(true);
    try {
      // 环境信息与指标流取同一台机器：综合视图 / 本机走无前缀路径，
      // 选中子节点时显式带节点前缀（不依赖全局改写，避免两处口径分叉）
      const overview = await getHostOverview(nodeUuid);
      setEnv(overview.environment);
      // 优先用指标采集时刻作基准（与环境时长同源），缺失时退回本地时刻
      setEnvSampledAt(overview.metrics?.collected_at || Date.now());
      setError("");
    } catch (e) {
      reportError(e, "加载宿主机运行信息");
      setError(e instanceof Error ? e.message : "加载宿主机信息失败");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [nodeUuid]);

  useEffect(() => {
    loadEnv();
  }, [loadEnv]);

  const warnings = metrics?.warnings ?? [];
  const streaming = status === "streaming";
  const streamLabel = streaming
    ? "实时推送"
    : degraded
      ? "轮询刷新"
      : status === "error"
        ? "连接失败"
        : "连接中";
  const streamHint = streaming
    ? "数据每秒推送"
    : degraded
      ? "实时通道不可用，已降级为每 10 秒定期刷新"
      : status === "error"
        ? "实时通道不可用，请检查网络或节点状态"
        : "正在建立连接";

  return (
    <Space orientation="vertical" size={16} style={{ width: "100%" }}>
      {error ? (
        <Alert
          type="warning"
          showIcon
          title="宿主机信息加载失败"
          description={error}
          action={
            <Button size="small" onClick={loadEnv}>
              重试
            </Button>
          }
        />
      ) : null}
      <Card
        size="small"
        title="宿主资源"
        extra={
          <Space size={8}>
            <Tag
              color={
                streaming
                  ? "green"
                  : degraded
                    ? "orange"
                    : status === "error"
                      ? "red"
                      : "orange"
              }
            >
              {streamLabel}
            </Tag>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {streamHint}
            </Typography.Text>
            {status === "error" ? (
              <Button size="small" onClick={reconnect}>
                重连
              </Button>
            ) : null}
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={refreshing}
              onClick={loadEnv}
            >
              刷新
            </Button>
          </Space>
        }
      >
        <ResourceCards
          metrics={metrics}
          loading={loading}
          cpuCores={env?.cpu_cores}
        />
      </Card>
      <PanelRuntimeCard />
      <EnvironmentCard env={env} loading={loading} sampledAt={envSampledAt} />
      <LoadCard metrics={metrics} loading={loading} cpuCores={env?.cpu_cores} />
      <GpuCard gpus={metrics?.gpu} loading={loading} />
      <TempCard temps={metrics?.temps} loading={loading} />
      <DiskList disks={metrics?.disks} loading={loading} />
      <NetworkCard
        env={env}
        metrics={metrics}
        loading={loading}
        streaming={streaming}
      />
      {warnings.length > 0 ? (
        <div className="host-warnings">
          部分指标采集失败：{warnings.join("；")}
        </div>
      ) : null}
    </Space>
  );
}
