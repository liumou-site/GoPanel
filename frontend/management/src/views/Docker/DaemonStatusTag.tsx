/**
 * Docker 配置项的「实际生效状态」标签。
 *
 * 为什么要有它：配置页只有开关时，用户分不清「我改了没重启」和「本来就
 * 没开」。标签把 daemon.json（意图）与引擎上报的运行时事实摆在一起：
 * 一致 = 已生效，不一致 = 待重启，读不到 = 未知（不臆断）。
 *
 * 口径与后端 Items.status 一一对应，颜色只在「需要用户动作」时变红。
 */
import { Tag, Tooltip } from "antd";
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  QuestionCircleOutlined,
} from "@ant-design/icons";
import type { DockerDaemonItemStatus } from "@/types/docker/response";

/** 单项状态标签（找不到该项时不渲染） */
export default function DaemonStatusTag({
  item,
}: {
  item?: DockerDaemonItemStatus;
}) {
  if (!item) return null;
  const { status, note, configured, runtime } = item;
  const detail = [
    configured ? `配置：${configured}` : null,
    runtime ? `实际：${runtime}` : null,
    note,
  ]
    .filter(Boolean)
    .join(" ｜ ");

  if (status === "pending_restart") {
    return (
      <Tooltip title={detail}>
        <Tag color="warning" icon={<ClockCircleOutlined />}>
          待重启生效
        </Tag>
      </Tooltip>
    );
  }
  if (status === "unknown") {
    return (
      <Tooltip title={detail}>
        <Tag icon={<QuestionCircleOutlined />}>状态未知</Tag>
      </Tooltip>
    );
  }
  return (
    <Tooltip title={detail}>
      <Tag color="success" icon={<CheckCircleOutlined />}>
        已生效
      </Tag>
    </Tooltip>
  );
}
