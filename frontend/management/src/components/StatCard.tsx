import { Card, Statistic } from "antd";
import type { KeyboardEvent, ReactNode } from "react";

interface StatCardProps {
  title: string; /** 卡片标题（必填） */
  value: string | number; /** 统计数值（必填） */
  icon?: ReactNode; /** 左侧图标（可选） */
  color?: string; /** 图标颜色（可选，默认主题色） */
  prefix?: ReactNode; /** 数值前缀单位（可选） */
  suffix?: ReactNode; /** 数值后缀单位（可选，如容器「运行/总数」的总数部分） */
  sub?: ReactNode; /** 数值下方补充行（可选，展示状态分布如「在线 5 · 离线 2」） */
  /** 点击卡片回调（可选；传入后卡片变为可点击并支持回车 / 空格触发） */
  onClick?: () => void;
  /** 悬停提示（可选，如「点击进入：网站管理」） */
  hint?: string;
}

export default function StatCard({
  title,
  value,
  icon,
  color,
  prefix,
  suffix,
  sub,
  onClick,
  hint,
}: StatCardProps) {
  /** 键盘可达：回车 / 空格等价于点击（卡片不是原生按钮，需自行处理） */
  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!onClick) return;
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      onClick();
    }
  };

  return (
    <Card
      hoverable
      size="small"
      className="gpt-stat-card"
      onClick={onClick}
      onKeyDown={handleKeyDown}
      role={onClick ? "button" : undefined}
      tabIndex={onClick ? 0 : undefined}
      style={onClick ? { cursor: "pointer" } : undefined}
    >
      {/* 原生 title 做悬停提示：不额外包 Tooltip，避免给卡片根节点加 ref 依赖 */}
      <div
        title={hint}
        style={{ display: "flex", alignItems: "center", gap: 12 }}
      >
        {icon && (
          <div
            className="gpt-stat-icon"
            style={{
              color: color || "var(--accent)",
            }}
          >
            {icon}
          </div>
        )}
        <div style={{ flex: 1, minWidth: 0 }}>
          <Statistic
            title={title}
            value={value}
            prefix={prefix}
            suffix={suffix}
          />
          {sub && <div style={{ fontSize: 12, marginTop: -4 }}>{sub}</div>}
        </div>
      </div>
    </Card>
  );
}
