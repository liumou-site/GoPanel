import { Card, Statistic } from "antd";
import type { ReactNode } from "react";

interface StatCardProps {
  title: string; /** 卡片标题（必填） */
  value: string | number; /** 统计数值（必填） */
  icon?: ReactNode; /** 左侧图标（可选） */
  color?: string; /** 图标颜色（可选，默认主题色） */
  prefix?: ReactNode; /** 数值前缀单位（可选） */
}

export default function StatCard({
  title,
  value,
  icon,
  color,
  prefix,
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
          <Statistic title={title} value={value} prefix={prefix} />
        </div>
      </div>
    </Card>
  );
}
