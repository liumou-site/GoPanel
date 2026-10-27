/** 概览数字卡：安装次数 / 实例数 / 活跃实例 / 升级次数 / 升级失败 / 应用安装总数 */
import { Card, Tooltip } from "antd";
import { formatNumber } from "@/utils/format";
import type { Overview } from "@/types";

interface CardItem {
  /** 卡片标题 */
  label: string;
  /** 数值 */
  value: number;
  /** 悬浮说明（口径解释） */
  tip: string;
}

/** 把概览拆成卡片清单（口径写在这里，避免散落在 JSX 里） */
function cardsOf(overview: Overview): CardItem[] {
  return [
    {
      label: "安装次数",
      value: overview.total_installs,
      tip: "累计接收到的安装事件数（首次上报记为一次安装）",
    },
    {
      label: "安装实例",
      value: overview.total_instances,
      tip: "去重后的实例数：一台机器重复上报只算一次",
    },
    {
      label: "活跃实例（30 天）",
      value: overview.active_instances,
      tip: "最近 30 天内有心跳或上报的实例数",
    },
    {
      label: "升级次数",
      value: overview.total_upgrades,
      tip: "版本号发生变化的上报次数累计",
    },
    {
      label: "升级失败",
      value: overview.upgrade_failed,
      tip: "上报中标记升级失败的次数（不计入成功升级）",
    },
    {
      label: "应用安装总数",
      value: overview.total_apps,
      tip: "所有实例当前安装的应用条目之和",
    },
  ];
}

export default function OverviewCards({
  overview,
}: {
  overview: Overview | null;
}) {
  const cards = overview ? cardsOf(overview) : [];
  return (
    <div className="stat-cards">
      {cards.map((item) => (
        <Tooltip key={item.label} title={item.tip}>
          <Card size="small">
            <div className="stat-card-value">{formatNumber(item.value)}</div>
            <div className="stat-card-label">{item.label}</div>
          </Card>
        </Tooltip>
      ))}
      {/* 无数据时保留骨架，避免页面高度跳变 */}
      {!overview ? <Card size="small" loading /> : null}
    </div>
  );
}
