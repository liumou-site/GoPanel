/**
 * 节点监控抽屉：实时性能 + 历史曲线
 *
 * 数据来源：
 *   - 实时：WS /api/node/<uuid>/system/metrics_stream（主节点反代隧道到节点），
 *     每秒推送；浏览器 WS 无法携带 Authorization 头、远程握手只剩会话 Cookie
 *     一条通道，失败时自动降级为 10 秒 REST 轮询同一 overview（见
 *     useHostMetricsStream 的显式节点模式）；环境信息（CPU 核数等）随首次
 *     overview 一次取全，不再参与轮询；
 *   - 历史：GET /api/hostnode/<uuid>/metrics?range=…（主节点侧时序库，已分桶聚合）。
 *
 * 两个请求都写全路径、不经全局节点前缀改写——抽屉看的是「这一台」，
 * 与当前全局选中哪台无关。
 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Button, Card, Drawer, Radio, Row, Col, Space, Tag } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getHostNodeMetrics, getNodeSystemOverview } from "@/api/hostnode";
import { useHostMetricsStream } from "@/hooks/useHostMetricsStream";
import type {
  HostNodeItem,
  HostNodeMetricRange,
  HostNodeMetricSeries,
} from "@/types/host/response";
import type { HostOverview } from "@/types/system/response";
import LoadCard from "@/views/Dashboard/host/LoadCard";
import ResourceCards from "@/views/Dashboard/host/ResourceCards";
import GpuCard from "@/views/Dashboard/host/GpuCard";
import DiskList from "@/views/Dashboard/host/DiskList";
import { reportError } from "@/utils/error";
import { equalsCI } from "@/utils/strEq";
import MetricTrendChart, { type TrendPoint } from "./MetricTrendChart";
// 复用仪表盘的宿主机卡片样式（那些组件只带自身逻辑，样式在模块目录内的 host.css）
import "@/views/Dashboard/host/host.css";
import "./hostnodes.css";

/** 可选时间区间 */
const RANGE_OPTIONS: { label: string; value: HostNodeMetricRange }[] = [
  { label: "1 小时", value: "1h" },
  { label: "6 小时", value: "6h" },
  { label: "24 小时", value: "24h" },
  { label: "7 天", value: "7d" },
];

const formatPercent = (value: number) => `${value.toFixed(1)}%`;

/** 网络速率格式化（字节/秒） */
function formatRate(bytesPerSecond: number): string {
  if (bytesPerSecond >= 1024 * 1024) {
    return `${(bytesPerSecond / 1024 / 1024).toFixed(2)} MB/s`;
  }
  if (bytesPerSecond >= 1024) {
    return `${(bytesPerSecond / 1024).toFixed(1)} KB/s`;
  }
  return `${bytesPerSecond.toFixed(0)} B/s`;
}

interface NodeMonitorDrawerProps {
  /** 被监控的节点；为 null 时抽屉关闭 */
  node: HostNodeItem | null;
  /** 关闭回调 */
  onClose: () => void;
}

export default function NodeMonitorDrawer({
  node,
  onClose,
}: NodeMonitorDrawerProps) {
  const uuid = node?.uuid || "";
  const [overview, setOverview] = useState<HostOverview | null>(null);
  const [envError, setEnvError] = useState("");
  const [series, setSeries] = useState<HostNodeMetricSeries | null>(null);
  const [range, setRange] = useState<HostNodeMetricRange>("1h");
  const [loadingHistory, setLoadingHistory] = useState(false);

  // 实时指标走 WS 流（显式绑定本抽屉节点，切换 / 关闭抽屉自动重连或断开；
  // 远程节点 WS 被会话约束阻断时 hook 内部降级为同前缀 REST 轮询）
  const {
    metrics: streamMetrics,
    status: streamStatus,
    degraded,
    reconnect: streamReconnect,
  } = useHostMetricsStream(uuid, !!node);

  /** 环境信息一次取全（CPU 核数等进程内基本不变，不参与实时流） */
  useEffect(() => {
    if (!uuid) return;
    let alive = true;
    getNodeSystemOverview(uuid)
      .then((data) => {
        if (alive) setOverview(data);
      })
      .catch((err) => {
        if (alive) setEnvError(reportError(err, "读取节点环境信息失败"));
      });
    return () => {
      alive = false;
    };
  }, [uuid]);

  /** 历史曲线（区间变化或手动刷新时重取） */
  const loadHistory = useCallback(async () => {
    if (!uuid) return;
    setLoadingHistory(true);
    try {
      setSeries(await getHostNodeMetrics(uuid, range));
    } catch (err) {
      reportError(err, "读取节点历史指标失败");
    } finally {
      setLoadingHistory(false);
    }
  }, [uuid, range]);

  useEffect(() => {
    if (!uuid) return;
    void loadHistory();
  }, [uuid, loadHistory]);

  const points = series?.points ?? [];
  const pickSeries = useMemo(
    () =>
      (selector: (point: (typeof points)[number]) => number): TrendPoint[] =>
        points.map((point) => ({ at: point.at, value: selector(point) })),
    [points],
  );

  // 实时指标以 WS 流为准；环境仍取自 overview（流只推指标）
  const metrics = streamMetrics ?? overview?.metrics;
  const env = overview?.environment;
  const streamFailed = streamStatus === "error";

  return (
    <Drawer
      title={
        <Space>
          <span>节点监控 · {node?.name}</span>
          {node && equalsCI(node.status, "online") ? (
            <Tag color="green">在线</Tag>
          ) : (
            <Tag color="red">离线</Tag>
          )}
        </Space>
      }
      size={900}
      open={!!node}
      onClose={onClose}
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={loadingHistory}
          onClick={() => void loadHistory()}
        >
          刷新曲线
        </Button>
      }
    >
      <Card
        size="small"
        title="实时性能"
        className="hostnode-monitor-card"
        extra={
          <Space size={6}>
            <Tag
              color={
                streamStatus === "streaming"
                  ? "green"
                  : degraded
                    ? "orange"
                    : "red"
              }
            >
              {streamStatus === "streaming"
                ? "实时推送"
                : degraded
                  ? "轮询刷新"
                  : "连接失败"}
            </Tag>
            {streamFailed ? (
              <Button size="small" type="link" onClick={streamReconnect}>
                重连
              </Button>
            ) : null}
          </Space>
        }
      >
        {envError && !metrics ? (
          <Alert
            type="warning"
            showIcon
            title="读取节点实时指标失败"
            description={`${envError}（节点离线或未接入时属正常现象，历史曲线仍可查看已采样数据）`}
          />
        ) : (
          <>
            <LoadCard
              metrics={metrics}
              loading={!overview}
              cpuCores={env?.cpu_cores}
            />
            <ResourceCards
              metrics={metrics}
              loading={!overview}
              cpuCores={env?.cpu_cores}
            />
            <GpuCard gpus={metrics?.gpu} loading={!overview} />
            <DiskList disks={metrics?.disks} loading={!overview} />
          </>
        )}
      </Card>

      <Card
        size="small"
        title="历史曲线"
        className="hostnode-monitor-card"
        extra={
          <Radio.Group
            size="small"
            optionType="button"
            buttonStyle="solid"
            value={range}
            onChange={(e) => setRange(e.target.value as HostNodeMetricRange)}
            options={RANGE_OPTIONS}
          />
        }
      >
        <div className="hostnode-trend-meta">
          样本 {series?.sample_count ?? 0} 个 · 聚合间隔{" "}
          {series?.interval_sec ?? 0}s · 保留窗口{" "}
          {series ? Math.round(series.retention_sec / 3600) : 0} 小时
          {loadingHistory ? " · 加载中…" : ""}
        </div>
        <Row gutter={[12, 12]}>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">CPU 使用率</div>
            <MetricTrendChart
              points={pickSeries((p) => p.cpu_percent)}
              color="var(--accent)"
              format={formatPercent}
              max={100}
            />
          </Col>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">内存使用率</div>
            <MetricTrendChart
              points={pickSeries((p) => p.mem_percent)}
              color="var(--accent-2)"
              format={formatPercent}
              max={100}
            />
          </Col>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">磁盘使用率</div>
            <MetricTrendChart
              points={pickSeries((p) => p.disk_percent)}
              color="var(--warning)"
              format={formatPercent}
              max={100}
              emptyText="暂无磁盘样本"
            />
          </Col>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">1 分钟负载</div>
            <MetricTrendChart
              points={pickSeries((p) => p.load1_pct)}
              color="var(--success)"
              format={formatPercent}
              max={100}
            />
          </Col>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">网络接收速率</div>
            <MetricTrendChart
              points={pickSeries((p) => p.net_rx_rate)}
              color="var(--accent-3, var(--accent))"
              format={formatRate}
            />
          </Col>
          <Col xs={24} lg={12}>
            <div className="hostnode-trend-title">网络发送速率</div>
            <MetricTrendChart
              points={pickSeries((p) => p.net_tx_rate)}
              color="var(--accent-3, var(--accent))"
              format={formatRate}
            />
          </Col>
        </Row>
      </Card>
    </Drawer>
  );
}
