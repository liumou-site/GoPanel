/**
 * 宿主机运行环境与实时性能面板（仪表盘首页）。
 *
 * 数据来源：{@link HostDataProvider}——环境信息一次拉取 + 指标流一份 WS，
 * 与右侧「网络」卡片共用同一条连接（见 HostDataContext.tsx）。
 * 首页只展示汇总数据，端口明细请到「主机管理 → 端口监控」查看。
 */
import { Alert, Card, Space, Button, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import EnvironmentCard from "./EnvironmentCard";
import LoadCard from "./LoadCard";
import ResourceCards from "./ResourceCards";
import DiskList from "./DiskList";
import PanelRuntimeCard from "./PanelRuntimeCard";
import TempCard from "./TempCard";
import GpuCard from "./GpuCard";
import { useHostData } from "./HostDataContext";
import "./host.css";

export default function HostPanel() {
  const {
    env,
    envSampledAt,
    loading,
    refreshing,
    error,
    reload,
    metrics,
    status,
    warnings,
    degraded,
    streaming,
    reconnect,
  } = useHostData();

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
            <Button size="small" onClick={reload}>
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
              onClick={reload}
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
          centered
        />
      </Card>
      <PanelRuntimeCard />
      <EnvironmentCard env={env} loading={loading} sampledAt={envSampledAt} />
      <LoadCard metrics={metrics} loading={loading} cpuCores={env?.cpu_cores} />
      <GpuCard gpus={metrics?.gpu} loading={loading} />
      <TempCard temps={metrics?.temps} loading={loading} />
      <DiskList disks={metrics?.disks} loading={loading} />
      {warnings.length > 0 ? (
        <div className="host-warnings">
          部分指标采集失败：{warnings.join("；")}
        </div>
      ) : null}
    </Space>
  );
}
