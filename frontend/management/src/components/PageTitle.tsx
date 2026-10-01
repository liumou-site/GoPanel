import { Typography } from "antd";
import type { ReactNode } from "react";

interface PageTitleProps {
  title: string; /** 页面主标题（必填） */
  subTitle?: string; /** 页面副标题/描述（可选） */
  extra?: ReactNode; /** 标题右侧操作区域（可选） */
}

export default function PageTitle({ title, subTitle, extra }: PageTitleProps) {
  return (
    <div
      style={{
        display: "flex",
        justifyContent: "space-between",
        alignItems: "flex-start",
        marginBottom: 20,
      }}
    >
      <div>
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
      {extra && <div>{extra}</div>}
    </div>
  );
}
