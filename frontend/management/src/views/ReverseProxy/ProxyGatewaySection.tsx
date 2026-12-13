/** 网站详情 · Web 网关服务版本与进程性能（自 ProxyDetail.tsx 拆分）。 */
import { useEffect, useState } from "react";
import { Alert, Descriptions, Spin, Tag, Typography } from "antd";
import { getProxyGatewayDetail } from "@/api/proxy";
import type { ProxyGatewayDetail } from "@/types/manager/network/proxy";
import { reportError } from "@/utils/error";
import { formatBytes, formatDateTime } from "@/utils/format";

/** 网关进程运行时长：秒转「N 天 N 小时 / N 小时 N 分钟」。 */
function formatGatewayUptime(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds));
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  if (days > 0) return hours > 0 ? `${days} 天 ${hours} 小时` : `${days} 天`;
  if (hours > 0)
    return minutes > 0 ? `${hours} 小时 ${minutes} 分钟` : `${hours} 小时`;
  return `${minutes} 分钟`;
}

export default function ProxyGatewaySection({
  open,
  uuid,
}: {
  open: boolean;
  uuid: string;
}) {
  const [gateway, setGateway] = useState<ProxyGatewayDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open || !uuid) {
      setGateway(null);
      setError("");
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError("");
    getProxyGatewayDetail(uuid)
      .then((data) => {
        if (!cancelled) setGateway(data);
      })
      .catch((err) => {
        if (!cancelled) setError(reportError(err, "加载网关服务详情失败"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, uuid]);

  return (
    <>
      <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
        Web 网关服务
      </div>
      {loading ? (
        <div style={{ padding: "12px 0" }}>
          <Spin size="small" /> 正在采集网关服务信息…
        </div>
      ) : error ? (
        <Alert type="error" showIcon message={error} />
      ) : gateway ? (
        <>
          {!gateway.metrics_available && gateway.metrics_error && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 8 }}
              message={gateway.metrics_error}
            />
          )}
          {gateway.warning && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 8 }}
              message={gateway.warning}
            />
          )}
          <Descriptions column={2} bordered size="small">
            <Descriptions.Item label="服务" span={2}>
              {gateway.display_name}
              {gateway.version && (
                <Tag color="blue" style={{ marginLeft: 6 }}>
                  {gateway.version}
                </Tag>
              )}
              <Tag color={gateway.running ? "green" : "red"}>
                {gateway.running ? "运行中" : "已停止"}
              </Tag>
              {!gateway.writable && <Tag color="orange">只读</Tag>}
            </Descriptions.Item>
            <Descriptions.Item label="运行方式">
              {gateway.run_mode === "docker" ? "容器" : "宿主原生"}
            </Descriptions.Item>
            <Descriptions.Item label="运行载体">
              {gateway.container || gateway.unit || gateway.container_id || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="配置目录" span={2}>
              <Typography.Text copyable={!!gateway.conf_dir}>
                {gateway.conf_dir || "-"}
              </Typography.Text>
            </Descriptions.Item>
            <Descriptions.Item label="PID">
              {gateway.metrics_available ? gateway.pid : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="CPU">
              {gateway.metrics_available
                ? `${gateway.cpu_percent.toFixed(1)}%`
                : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="内存 RSS">
              {gateway.metrics_available
                ? formatBytes(gateway.memory_rss_bytes)
                : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="线程">
              {gateway.metrics_available ? gateway.thread_count : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="进程 / Worker">
              {gateway.metrics_available
                ? `${gateway.process_count} / ${gateway.worker_count}`
                : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="运行时长">
              {gateway.metrics_available
                ? formatGatewayUptime(gateway.uptime_seconds)
                : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="ESTABLISHED 连接">
              {gateway.metrics_available ? gateway.connections : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="采集时间">
              {formatDateTime(gateway.collected_at)}
            </Descriptions.Item>
          </Descriptions>
        </>
      ) : null}
    </>
  );
}
