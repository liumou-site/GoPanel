/** 服务运行状态 / 自启状态 / 版本号标签 */

import { Tag } from "antd";
import type { ServiceStatus } from "@/types/services/response";

/** formatVersion 给版本号补 v 前缀展示 */
export function formatVersion(version: string) {
  return version.startsWith("v") ? version : `v${version}`;
}

/** 运行状态 → 标签（颜色 + 文案）。容器形态按容器状态展示，宿主机按 systemd 状态展示 */
export function ServiceStateTag({ status }: { status: ServiceStatus }) {
  if (!status.installed) {
    return <Tag color="default">未安装</Tag>;
  }
  if (status.run_mode === "docker") {
    switch (status.container?.state ?? status.active_state) {
      case "running":
        return <Tag color="success">运行中</Tag>;
      case "exited":
      case "dead":
        return <Tag color="warning">已停止</Tag>;
      case "paused":
        return <Tag color="warning">已暂停</Tag>;
      case "restarting":
        return <Tag color="processing">重启中</Tag>;
      case "created":
        return <Tag color="default">已创建</Tag>;
      default:
        return <Tag color="default">未知</Tag>;
    }
  }
  switch (status.active_state) {
    case "active":
      return <Tag color="success">运行中</Tag>;
    case "failed":
      return <Tag color="error">运行失败</Tag>;
    case "inactive":
      return <Tag color="warning">已停止</Tag>;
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

/** 容器重启策略标签（容器形态：自启看 restart 参数值） */
export function ServiceRestartPolicyTag({ status }: { status: ServiceStatus }) {
  const policy = status.container?.restart_policy ?? "";
  const map: Record<string, { color: string; text: string }> = {
    always: { color: "processing", text: "自启 restart=always" },
    "unless-stopped": {
      color: "processing",
      text: "自启 restart=unless-stopped",
    },
    "on-failure": { color: "orange", text: "异常重启 restart=on-failure" },
    no: { color: "default", text: "不自启 restart=no" },
  };
  const item = map[policy] ?? { color: "default", text: "restart 未知" };
  return <Tag color={item.color}>{item.text}</Tag>;
}
