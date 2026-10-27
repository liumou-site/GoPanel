/**
 * 公共统计页（统计端首页）
 *
 * 统计端没有管理员账号：打开即是数据看板，只读、无需登录。
 * 数据全部来自只读聚合接口（/api/statistics/*），不暴露任何单台实例的信息。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Spin, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import {
  getAppRank,
  getArchs,
  getOverview,
  getTrend,
  getVersions,
} from "@/api/statistics";
import { formatDateTime } from "@/utils/format";
import type {
  AppRank,
  ArchRank,
  Overview,
  TrendPoint,
  VersionRank,
} from "@/types";
import OverviewCards from "./OverviewCards";
import { AppRankCard, ArchCard, VersionCard } from "./RankLists";
import TrendChart from "./TrendChart";

export default function StatisticsPage() {
  const [overview, setOverview] = useState<Overview | null>(null);
  const [versions, setVersions] = useState<VersionRank[]>([]);
  const [archs, setArchs] = useState<ArchRank[]>([]);
  const [apps, setApps] = useState<AppRank[]>([]);
  const [trend, setTrend] = useState<TrendPoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      // 并行取回全部看板数据：任何一个失败都按「整体失败」提示，避免半张看板
      const [overviewData, versionData, archData, appData, trendData] =
        await Promise.all([
          getOverview(),
          getVersions(10),
          getArchs(10),
          getAppRank(20),
          getTrend(30),
        ]);
      setOverview(overviewData);
      setVersions(versionData || []);
      setArchs(archData || []);
      setApps(appData || []);
      setTrend(trendData || []);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载统计数据失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="stat-page">
      <div className="stat-header">
        <Typography.Title level={4} style={{ margin: 0 }}>
          GoPanel 安装统计
        </Typography.Title>
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => void load()}
        >
          刷新
        </Button>
      </div>
      <p className="stat-subtitle">
        匿名统计：只采集版本号、系统架构与已安装应用清单，不含站点域名、访问日志与配置内容。
      </p>

      {error ? (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message="统计数据加载失败"
          description={error}
        />
      ) : null}

      <Spin spinning={loading && !overview}>
        <OverviewCards overview={overview} />
        <div className="stat-grid">
          <TrendChart points={trend} />
          <AppRankCard rows={apps} />
          <VersionCard rows={versions} />
          <ArchCard rows={archs} />
        </div>
      </Spin>

      <div className="stat-footer">
        {overview?.updated_at
          ? `统计生成时间：${formatDateTime(overview.updated_at)}`
          : "统计生成时间：--"}
        <br />
        数据来源：各实例自主上报（默认开启，可在「系统设置 → 数据共享」关闭）
      </div>
    </div>
  );
}
