/**
 * 公共统计页（统计端首页）
 *
 * 统计端没有管理员账号：打开即是数据看板，只读、无需登录。
 * 数据全部来自只读聚合接口（/api/statistics/*），不暴露任何单台实例的信息。
 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Segmented, Spin, Typography } from "antd";
import {
  AreaChartOutlined,
  InfoCircleOutlined,
  MoonFilled,
  ReloadOutlined,
  SunFilled,
} from "@ant-design/icons";
import {
  getAppsPaged,
  getArchsPaged,
  getOverview,
  getTrend,
  getVersionsPaged,
} from "@/api/statistics";
import { useTheme } from "@/context/ThemeContext";
import type { TextContrast } from "@/context/ThemeContext";
import { formatDateTime } from "@/utils/format";
import type {
  AppRank,
  ArchRank,
  Overview,
  PagedRank,
  TrendPoint,
  VersionRank,
} from "@/types";
import OverviewCards from "./OverviewCards";
import { AppRankCard, ArchCard, VersionCard } from "./RankLists";
import TrendChart from "./TrendChart";

/** 主页每页条数：默认仅显示 Top 10，完整数据由各卡片独立翻页查询 */
const HOME_PAGE_SIZE = 10;

/** 空分页结果（首屏占位） */
function emptyPage<T>(): PagedRank<T> {
  return { list: [], total: 0, page: 1, page_size: HOME_PAGE_SIZE };
}

/** 背景光斑：与管理中心同一套场景（渐变 + 合成位移，不使用大面积 blur） */
function BackgroundLayer() {
  return (
    <div className="gpt-bg" aria-hidden>
      <div className="gpt-bg-blob gpt-bg-blob--1" />
      <div className="gpt-bg-blob gpt-bg-blob--2" />
      <div className="gpt-bg-blob gpt-bg-blob--3" />
      <div className="gpt-bg-blob gpt-bg-blob--4" />
    </div>
  );
}

export default function StatisticsPage() {
  const [overview, setOverview] = useState<Overview | null>(null);
  const [versions, setVersions] =
    useState<PagedRank<VersionRank>>(emptyPage<VersionRank>());
  const [archs, setArchs] =
    useState<PagedRank<ArchRank>>(emptyPage<ArchRank>());
  const [apps, setApps] = useState<PagedRank<AppRank>>(emptyPage<AppRank>());
  const [trend, setTrend] = useState<TrendPoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const { isDark, toggleTheme, textContrast, setTextContrast } = useTheme();

  // 三类排行各自独立分页：翻页只刷新对应卡片（当前页码由分页数据 data.page 承载），
  // 「刷新」回到第一页（主页定位即 Top 10）

  // 各排行的分页加载器：独立请求对应页，失败只留控制台日志（卡片保持原数据）
  const loadVersions = useCallback(async (page: number) => {
    try {
      setVersions(await getVersionsPaged(page, HOME_PAGE_SIZE));
    } catch (err) {
      console.warn("版本分布加载失败", err);
    }
  }, []);
  const loadArchs = useCallback(async (page: number) => {
    try {
      setArchs(await getArchsPaged(page, HOME_PAGE_SIZE));
    } catch (err) {
      console.warn("架构分布加载失败", err);
    }
  }, []);
  const loadApps = useCallback(async (page: number) => {
    try {
      setApps(await getAppsPaged(page, HOME_PAGE_SIZE));
    } catch (err) {
      console.warn("应用排行加载失败", err);
    }
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      // 并行取回全部看板数据（排行为第一页 = Top 10）：任何一个失败都按「整体失败」提示
      const [overviewData, versionData, archData, appData, trendData] =
        await Promise.all([
          getOverview(),
          getVersionsPaged(1, HOME_PAGE_SIZE),
          getArchsPaged(1, HOME_PAGE_SIZE),
          getAppsPaged(1, HOME_PAGE_SIZE),
          getTrend(30),
        ]);
      setOverview(overviewData);
      setVersions(versionData);
      setArchs(archData);
      setApps(appData);
      setTrend(trendData);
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
    <>
      <BackgroundLayer />
      <div className="stat-page">
        <header className="stat-header glass">
          <div className="stat-brand">
            <div className="stat-brand-icon">
              <AreaChartOutlined />
            </div>
            <div>
              <Typography.Title level={4} className="stat-title">
                GoPanel 安装统计
              </Typography.Title>
              <Typography.Text className="stat-brand-sub">
                公开只读看板 · 匿名聚合数据
              </Typography.Text>
            </div>
          </div>
          <div className="stat-header-actions">
            {/* 明亮主题文字对比度：仅浅色模式显示（深色主题对比度已足够） */}
            {!isDark && (
              <Segmented
                size="small"
                value={textContrast}
                onChange={(v) => setTextContrast(v as TextContrast)}
                options={[
                  { label: "柔和", value: "soft" },
                  { label: "标准", value: "standard" },
                  { label: "高对比", value: "vivid" },
                ]}
              />
            )}
            <button
              type="button"
              className="gpt-icon-button"
              onClick={toggleTheme}
              title={isDark ? "切换到浅色" : "切换到深色"}
              aria-label="切换主题"
            >
              {isDark ? <SunFilled /> : <MoonFilled />}
            </button>
            <Button
              className="stat-refresh"
              icon={<ReloadOutlined />}
              loading={loading}
              onClick={() => void load()}
            >
              刷新
            </Button>
          </div>
        </header>

        <div className="stat-notice">
          <InfoCircleOutlined />
          <span>
            匿名统计：只采集版本号、系统架构与已安装应用清单，不含站点域名、访问日志与配置内容。
          </span>
        </div>

        {error ? (
          <Alert
            type="error"
            showIcon
            style={{ marginBottom: 16 }}
            title="统计数据加载失败"
            description={error}
          />
        ) : null}

        <Spin spinning={loading && !overview}>
          <section className="stat-section">
            <div className="stat-section-head">
              <span className="stat-section-bar" />
              数据概览
              <span className="stat-section-hint">累计 / 近 30 天</span>
            </div>
            <OverviewCards overview={overview} />
          </section>
          <section className="stat-section">
            <div className="stat-section-head">
              <span className="stat-section-bar" />
              趋势与分布
              <span className="stat-section-hint">最近 30 天</span>
            </div>
            <div className="stat-grid">
              <TrendChart points={trend} />
              <AppRankCard
                data={apps}
                onPageChange={(page) => void loadApps(page)}
              />
              <VersionCard
                data={versions}
                onPageChange={(page) => void loadVersions(page)}
              />
              <ArchCard
                data={archs}
                onPageChange={(page) => void loadArchs(page)}
              />
            </div>
          </section>
        </Spin>

        <div className="stat-footer">
          {overview?.updated_at
            ? `统计生成时间：${formatDateTime(overview.updated_at)}`
            : "统计生成时间：--"}
          <br />
          数据来源：各实例自主上报（默认开启，可在「系统设置 → 数据共享」关闭）
        </div>
      </div>
    </>
  );
}
