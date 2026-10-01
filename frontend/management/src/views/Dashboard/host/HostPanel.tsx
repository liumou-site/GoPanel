/**
 * 宿主机运行环境与实时性能面板（仪表盘首页）。
 *
 * 数据来源：GET /manager/system/overview（环境信息 + 实时指标）。
 * 环境信息基本不变，只取一次；性能指标按 intervalMs（默认 5 秒）轮询刷新，
 * 因此前端不做整体 loading 阻塞，避免刷新时页面闪烁。
 * 首页只展示汇总数据，端口明细请到「主机管理 → 端口监控」查看。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Card, Space, Button, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getHostOverview } from "@/api/system";
import type { HostOverview } from "@/types/system/response";
import { reportError } from "@/utils/error";
import EnvironmentCard from "./EnvironmentCard";
import LoadCard from "./LoadCard";
import ResourceCards from "./ResourceCards";
import DiskList from "./DiskList";
import NetworkCard from "./NetworkCard";
import TempCard from "./TempCard";
import "./host.css";

/** 指标轮询间隔（毫秒） */
const REFRESH_INTERVAL = 5000;

export default function HostPanel() {
  const [data, setData] = useState<HostOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string>("");
  const timerRef = useRef<number | null>(null);

  const load = useCallback(async (silent: boolean) => {
    if (!silent) setRefreshing(true);
    try {
      const overview = await getHostOverview();
      setData(overview);
      setError("");
    } catch (e) {
      reportError(e, "加载宿主机运行信息");
      // 静默轮询失败不打扰用户，仅在首次加载时提示
      if (!silent) {
        setError(e instanceof Error ? e.message : "加载宿主机信息失败");
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    load(false);
    timerRef.current = window.setInterval(() => load(true), REFRESH_INTERVAL);
    return () => {
      if (timerRef.current !== null) {
        window.clearInterval(timerRef.current);
        timerRef.current = null;
      }
    };
  }, [load]);

  const env = data?.environment;
  const metrics = data?.metrics;
  const warnings = metrics?.warnings ?? [];

  return (
    <Space direction="vertical" size={16} style={{ width: "100%" }}>
      {error ? (
        <Alert
          type="warning"
          showIcon
          message="宿主机信息加载失败"
          description={error}
          action={
            <Button size="small" onClick={() => load(false)}>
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
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              每 {REFRESH_INTERVAL / 1000} 秒自动刷新
            </Typography.Text>
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={refreshing}
              onClick={() => load(false)}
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
      <EnvironmentCard env={env} loading={loading} />
      <LoadCard metrics={metrics} loading={loading} cpuCores={env?.cpu_cores} />
      <TempCard temps={metrics?.temps} loading={loading} />
      <DiskList disks={metrics?.disks} loading={loading} />
      <NetworkCard env={env} metrics={metrics} loading={loading} />
      {warnings.length > 0 ? (
        <div className="host-warnings">
          部分指标采集失败：{warnings.join("；")}
        </div>
      ) : null}
    </Space>
  );
}
