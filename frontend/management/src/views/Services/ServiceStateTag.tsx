/** 服务运行状态 / 自启状态 / 版本号标签（宿主机 systemd 与容器统一语义） */

import { Tag } from "antd";
import type { ServiceStatus } from "@/types/services/response";

/** formatVersion 给版本号补 v 前缀展示 */
export function formatVersion(version: string) {
  return version.startsWith("v") ? version : `v${version}`;
}

/** 运行状态 → 标签（颜色 + 文案） */
export function ServiceStateTag({ status }: { status: ServiceStatus }) {
  if (!status.installed) {
    return <Tag color="default">未安装</Tag>;
  }
  if (status.running) return <Tag color="success">运行中</Tag>;
  switch (status.active_state) {
    case "failed":
      return <Tag color="error">运行失败</Tag>;
    case "inactive":
    case "exited":
    case "stopped":
      return <Tag color="warning">已停止</Tag>;
    case "restarting":
      return <Tag color="error">重启中</Tag>;
    default:
      return <Tag color="default">未知</Tag>;
  }
}

/** 开机自启状态标签（宿主机 systemd 语义） */
export function ServiceEnabledTag({ enabled }: { enabled: boolean }) {
  return (
    <Tag color={enabled ? "processing" : "default"}>
      {enabled ? "已开启自启" : "未开启自启"}
    </Tag>
  );
}
