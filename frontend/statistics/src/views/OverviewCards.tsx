/** 概览数字卡：安装次数 / 实例数 / 活跃实例 / 升级次数 / 升级失败 / 应用安装总数 */
import type { CSSProperties, ReactNode } from "react";
import { Card, Statistic, Tooltip } from "antd";
import {
  AppstoreOutlined,
  CloudServerOutlined,
  DownloadOutlined,
  RiseOutlined,
  ThunderboltOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import { formatNumber } from "@/utils/format";
import type { Overview } from "@/types";

interface CardItem {
  /** 卡片标题 */
  label: string;
  /** 数值 */
  value: number;
  /** 悬浮说明（口径解释） */
  tip: string;
  /** 卡片图标（与管理中心一致：图标 + 数字横向排布） */
  icon: ReactNode;
  /** 图标色板变量（明暗同值） */
  color: string;
}

/** 把概览拆成卡片清单（口径写在这里，避免散落在 JSX 里） */
function cardsOf(overview: Overview): CardItem[] {
  return [
    {
      label: "安装次数",
      value: overview.total_installs,
      tip: "累计接收到的安装事件数（首次上报记为一次安装）",
      icon: <DownloadOutlined />,
      color: "var(--accent)",
    },
    {
      label: "安装实例",
      value: overview.total_instances,
      tip: "去重后的实例数：一台机器重复上报只算一次",
      icon: <CloudServerOutlined />,
      color: "var(--accent-2)",
    },
    {
      label: "活跃实例（30 天）",
      value: overview.active_instances,
      tip: "最近 30 天内有心跳或上报的实例数",
      icon: <ThunderboltOutlined />,
      color: "var(--success)",
    },
    {
      label: "升级次数",
      value: overview.total_upgrades,
      tip: "版本号发生变化的上报次数累计",
      icon: <RiseOutlined />,
      color: "var(--warning)",
    },
    {
      label: "升级失败",
      value: overview.upgrade_failed,
      tip: "上报中标记升级失败的次数（不计入成功升级）",
      icon: <WarningOutlined />,
      color: "var(--danger)",
    },
    {
      label: "应用安装总数",
      value: overview.total_apps,
      tip: "所有实例当前安装的应用条目之和",
      icon: <AppstoreOutlined />,
      color: "var(--accent-3)",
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
      {cards.length === 0
        ? // 无数据时保留六张骨架，避免页面高度跳变
          Array.from({ length: 6 }, (_, index) => (
            <Card
              key={index}
              size="small"
              className="stat-overview-card"
              loading
            />
          ))
        : cards.map((item) => (
            <Tooltip key={item.label} title={item.tip}>
              <Card size="small" hoverable className="stat-overview-card">
                <div className="stat-overview-inner">
                  <div
                    className="stat-overview-icon"
                    style={
                      {
                        color: item.color,
                        "--stat-color": item.color,
                      } as CSSProperties
                    }
                  >
                    {item.icon}
                  </div>
                  <div className="stat-overview-content">
                    <Statistic
                      title={item.label}
                      value={formatNumber(item.value)}
                    />
                  </div>
                </div>
              </Card>
            </Tooltip>
          ))}
    </div>
  );
}
