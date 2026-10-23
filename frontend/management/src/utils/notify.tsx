/** 通知级别展示配置与标签（NotifyBell / 通知中心共用） */
import { Tag } from "antd";
import type { NotifyLevel, NotifyMessage } from "@/types/notify/response";

/** 级别展示配置（标签颜色 / 文案） */
export const LEVEL_META: Record<NotifyLevel, { color: string; label: string }> =
  {
    info: { color: "processing", label: "信息" },
    warn: { color: "warning", label: "警告" },
    error: { color: "error", label: "错误" },
  };

/** 级别标签（未知级别回退信息） */
export function NotifyLevelTag({ level }: { level: NotifyLevel }) {
  const meta = LEVEL_META[level] ?? { color: "processing", label: "信息" };
  return <Tag color={meta.color}>{meta.label}</Tag>;
}

/**
 * 节点标签：多节点部署下标识消息来自哪台机器。
 *
 * 消息带 node_uuid 的是节点事件，显示发布时刻的节点名快照（改名不回填）；
 * 不带的是本机 / 全局事件，显示「本机」——多节点下不标注反而让人分不清
 * 「面板要升级」说的是哪台。仅当后端判定为多节点部署时由调用方渲染。
 */
export function NotifyNodeTag({ msg }: { msg: NotifyMessage }) {
  if (msg.node_uuid) {
    return (
      <Tag color="geekblue" style={{ marginInlineEnd: 0 }}>
        {msg.node_name || msg.node_uuid}
      </Tag>
    );
  }
  return <Tag style={{ marginInlineEnd: 0 }}>本机</Tag>;
}
