import { Card, Statistic } from "antd";
import type { ReactNode } from "react";

interface StatCardProps {
  title: string; /** 卡片标题（必填） */
  value: string | number; /** 统计数值（必填） */
  icon?: ReactNode; /** 左侧图标（可选） */
  color?: string; /** 图标颜色（可选，默认主题色） */
  prefix?: ReactNode; /** 数值前缀单位（可选） */
  suffix?: ReactNode; /** 数值后缀单位（可选，如容器「运行/总数」的总数部分） */
  sub?: ReactNode; /** 数值下方补充行（可选，展示状态分布如「在线 5 · 离线 2」） */
}

export default function StatCard({
  title,
  value,
  icon,
  color,
  prefix,
  suffix,
  sub,
}: StatCardProps) {
  return (
    <Card hoverable className="gpt-stat-card">
      <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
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
          {sub && (
            <div style={{ fontSize: 12, marginTop: -4 }}>{sub}</div>
          )}
        </div>
      </div>
    </Card>
  );
}
