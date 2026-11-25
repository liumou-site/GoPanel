/** 排行列表：版本分布 / 架构分布 / 应用安装排行（统一的行式布局，窄屏也不挤） */
import type { ReactNode } from "react";
import { Card, Empty, Pagination, Progress, Tag } from "antd";
import { AppstoreOutlined, CodeOutlined, HddOutlined } from "@ant-design/icons";
import { archLabel, channelLabel, formatNumber } from "@/utils/format";
import type { AppRank, ArchRank, PagedRank, VersionRank } from "@/types";

/** 单行排行条目 */
interface RankRow {
  /** 行主体（名称） */
  name: string;
  /** 次要信息（版本 / 仓库等） */
  meta?: string;
  /** 右侧数值 */
  value: number;
  /** 行尾徽标（如版本类型） */
  badge?: string;
}

/** 卡片标题：图标 + 文案（与管理中心面板标题同构） */
function PanelTitle({
  icon,
  color,
  children,
}: {
  icon: ReactNode;
  color: string;
  children: ReactNode;
}) {
  return (
    <span className="stat-card-title">
      <span style={{ color }}>{icon}</span>
      {children}
    </span>
  );
}

/** 通用排行列表 */
function RankList({ rows, unit }: { rows: RankRow[]; unit: string }) {
  if (rows.length === 0) {
    return (
      <Empty description="暂无数据" image={Empty.PRESENTED_IMAGE_SIMPLE} />
    );
  }
  const max = Math.max(...rows.map((item) => item.value), 1);
  return (
    <div>
      {rows.map((row, index) => (
        <div className="stat-rank-row" key={`${row.name}-${index}`}>
          <span className={`stat-rank-index${index < 3 ? " is-top" : ""}`}>
            {index + 1}
          </span>
          <div className="stat-rank-main">
            <div className="stat-rank-name">
              {row.name}
              {row.badge ? (
                <Tag style={{ marginLeft: 6, fontSize: 11 }}>{row.badge}</Tag>
              ) : null}
            </div>
            {row.meta ? <div className="stat-rank-meta">{row.meta}</div> : null}
            <Progress
              percent={Math.round((row.value / max) * 100)}
              showInfo={false}
              size="small"
              strokeColor={{ from: "#0a84ff", to: "#5e5ce6" }}
              style={{ marginBottom: 0 }}
            />
          </div>
          <span className="stat-rank-value">
            {formatNumber(row.value)}
            <span className="stat-rank-unit">{unit}</span>
          </span>
        </div>
      ))}
    </div>
  );
}

/** 卡片内分页条：总数超过当前页条数时出现，翻页由各卡片独立请求 */
function CardPager({
  data,
  onChange,
}: {
  data: PagedRank<unknown>;
  onChange: (page: number) => void;
}) {
  if (data.total <= data.page_size) {
    return null;
  }
  return (
    <Pagination
      size="small"
      current={data.page}
      pageSize={data.page_size}
      total={data.total}
      showSizeChanger={false}
      onChange={onChange}
      style={{ marginTop: 14, textAlign: "center" }}
    />
  );
}

/** 版本分布 */
export function VersionCard({
  data,
  onPageChange,
}: {
  data: PagedRank<VersionRank>;
  onPageChange: (page: number) => void;
}) {
  return (
    <Card
      size="small"
      className="stat-panel-card"
      title={
        <PanelTitle icon={<CodeOutlined />} color="var(--accent)">
          版本分布
        </PanelTitle>
      }
    >
      <RankList
        unit="台"
        rows={data.list.map((item) => ({
          name: item.version ? `v${item.version}` : "未知版本",
          meta: "版本号分布（按实例去重）",
          value: item.instances,
          badge: channelLabel(item.channel),
        }))}
      />
      <CardPager data={data} onChange={onPageChange} />
    </Card>
  );
}

/** 架构分布 */
export function ArchCard({
  data,
  onPageChange,
}: {
  data: PagedRank<ArchRank>;
  onPageChange: (page: number) => void;
}) {
  return (
    <Card
      size="small"
      className="stat-panel-card"
      title={
        <PanelTitle icon={<HddOutlined />} color="var(--accent-2)">
          架构分布
        </PanelTitle>
      }
    >
      <RankList
        unit="台"
        rows={data.list.map((item) => ({
          name: archLabel(item.arch),
          meta: "CPU 架构分布（按实例去重）",
          value: item.instances,
        }))}
      />
      <CardPager data={data} onChange={onPageChange} />
    </Card>
  );
}

/** 应用安装次数排行 */
export function AppRankCard({
  data,
  onPageChange,
}: {
  data: PagedRank<AppRank>;
  onPageChange: (page: number) => void;
}) {
  return (
    <Card
      size="small"
      className="stat-panel-card"
      title={
        <PanelTitle icon={<AppstoreOutlined />} color="var(--success)">
          应用安装排行
        </PanelTitle>
      }
    >
      <RankList
        unit="次"
        rows={data.list.map((item) => ({
          name: item.name || item.ident,
          meta: [
            item.ident,
            item.repo_key,
            item.latest_version && `v${item.latest_version}`,
          ]
            .filter(Boolean)
            .join(" · "),
          value: item.installs,
        }))}
      />
      <CardPager data={data} onChange={onPageChange} />
    </Card>
  );
}
