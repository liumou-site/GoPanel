/** 任务进度状态图标与文案（颜色走主题 token，明暗主题都可读）。 */
import type { ReactElement } from "react";
import {
  CheckCircleFilled,
  CloseCircleFilled,
  MinusCircleFilled,
  SyncOutlined,
} from "@ant-design/icons";

interface StatusColors {
  success: string;
  error: string;
  warning: string;
  running: string;
}

export function taskStatusView(
  status: string,
  subject: string,
  runningHint: string,
  colors: StatusColors,
): { icon: ReactElement; text: string } {
  switch (status) {
    case "success":
      return {
        icon: <CheckCircleFilled style={{ color: colors.success }} />,
        text: `${subject}成功`,
      };
    case "failed":
      return {
        icon: <CloseCircleFilled style={{ color: colors.error }} />,
        text: `${subject}失败`,
      };
    case "canceled":
      return {
        icon: <MinusCircleFilled style={{ color: colors.warning }} />,
        text: "任务已取消",
      };
    default:
      return {
        icon: <SyncOutlined spin style={{ color: colors.running }} />,
        text: runningHint,
      };
  }
}
