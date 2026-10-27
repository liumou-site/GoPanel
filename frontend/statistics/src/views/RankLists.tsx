/** 排行列表：版本分布 / 架构分布 / 应用安装排行（统一的行式布局，窄屏也不挤） */
import { Card, Empty, Progress, Tag } from "antd";
import { archLabel, channelLabel, formatNumber } from "@/utils/format";
import type { AppRank, ArchRank, VersionRank } from "@/types";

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
          <span className="stat-rank-index">{index + 1}</span>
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
              style={{ marginBottom: 0 }}
            />
          </div>
          <span className="stat-rank-value">
            {formatNumber(row.value)}
            <span style={{ fontSize: 11, opacity: 0.6 }}> {unit}</span>
          </span>
        </div>
      ))}
    </div>
  );
}

/** 版本分布 */
export function VersionCard({ rows }: { rows: VersionRank[] }) {
  return (
    <Card size="small" title="版本分布">
      <RankList
        unit="台"
        rows={rows.map((item) => ({
          name: item.version ? `v${item.version}` : "未知版本",
          meta: "版本号分布（按实例去重）",
          value: item.instances,
          badge: channelLabel(item.channel),
        }))}
      />
    </Card>
  );
}

/** 架构分布 */
export function ArchCard({ rows }: { rows: ArchRank[] }) {
  return (
    <Card size="small" title="架构分布">
      <RankList
        unit="台"
        rows={rows.map((item) => ({
          name: archLabel(item.arch),
          meta: "CPU 架构分布（按实例去重）",
          value: item.instances,
        }))}
      />
    </Card>
  );
}

/** 应用安装次数排行 */
export function AppRankCard({ rows }: { rows: AppRank[] }) {
  return (
    <Card size="small" title="应用安装排行">
      <RankList
        unit="次"
        rows={rows.map((item) => ({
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
    </Card>
  );
}
