/** 安装执行进度视图 */

import { Progress, Typography } from "antd";

interface InstallProgressProps {
  progress: number; /** 安装进度百分比 0-100（必填） */
  progressInfo: string; /** 当前进度描述文字（必填） */
}

export default function InstallProgress({
  progress,
  progressInfo,
}: InstallProgressProps) {
  return (
    <div style={{ padding: "24px 0" }}>
      <div style={{ textAlign: "center", marginBottom: 16 }}>
        <Typography.Text strong style={{ fontSize: 16 }}>
          {progressInfo}
        </Typography.Text>
      </div>
      <Progress
        percent={progress}
        status={progress >= 100 ? "success" : "active"}
        strokeColor={{ from: "#108ee9", to: "#87d068" }}
      />
      <div
        style={{
          textAlign: "center",
          marginTop: 12,
          color: "var(--motrix-text-muted)",
          fontSize: 12,
        }}
      >
        正在创建数据库表和初始化数据，请勿关闭页面...
      </div>
    </div>
  );
}
