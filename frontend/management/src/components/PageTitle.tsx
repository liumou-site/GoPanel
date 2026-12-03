import { Typography } from "antd";
import type { ReactNode } from "react";

interface PageTitleProps {
  title: string; /** 页面主标题（必填） */
  subTitle?: string; /** 页面副标题/描述（可选） */
  notice?: ReactNode; /** 标题与右侧操作之间的行内提示（可选） */
  extra?: ReactNode; /** 标题右侧操作区域（可选） */
}

export default function PageTitle({
  title,
  subTitle,
  notice,
  extra,
}: PageTitleProps) {
  return (
    <div
      style={{
        display: "flex",
        alignItems: "flex-start",
        marginBottom: 20,
        gap: 24,
      }}
    >
      <div style={{ flexShrink: 0 }}>
        <Typography.Title
          level={3}
          style={{ margin: 0, fontWeight: 800, letterSpacing: 0.3 }}
        >
          {title}
        </Typography.Title>
        {subTitle && (
          <Typography.Text type="secondary" style={{ fontSize: 13 }}>
            {subTitle}
          </Typography.Text>
        )}
      </div>
      {notice ? (
        <div style={{ flex: 1, minWidth: 0, paddingTop: 7 }}>{notice}</div>
      ) : (
        <div style={{ flex: 1 }} />
      )}
      {extra && <div style={{ flexShrink: 0 }}>{extra}</div>}
    </div>
  );
}
