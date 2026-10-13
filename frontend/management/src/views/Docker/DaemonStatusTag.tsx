/**
 * Docker 配置项的「生效状态」标签：把配置值与实际生效值摆在一起。
 *
 * 为什么不是只标一个「已生效 / 未生效」：用户真正要回答的问题是
 * 「现在实际在用什么」。只给结论看不出差别，所以标签上直接写两个值 ——
 *
 *   ✓ 已生效  开 / 开        （配置值 / 实际值）
 *   ⏱ 待重启  开 / 关
 *   ? 未知    开 /  —
 *
 * 鼠标悬浮给完整说明（含 Dockerd 默认值这类上下文）。
 */
import { Tag, Tooltip } from "antd";
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  QuestionCircleOutlined,
} from "@ant-design/icons";
import type { DockerDaemonItemStatus } from "@/types/docker/response";

/** 状态标签的文案与颜色（口径与后端 Items.status 一一对应） */
const STATUS_TEXT: Record<
  string,
  { text: string; color?: string; icon: React.ReactNode }
> = {
  active: { text: "已生效", color: "success", icon: <CheckCircleOutlined /> },
  pending_restart: {
    text: "待重启",
    color: "warning",
    icon: <ClockCircleOutlined />,
  },
  unknown: { text: "状态未知", icon: <QuestionCircleOutlined /> },
};

export default function DaemonStatusTag({
  item,
}: {
  item?: DockerDaemonItemStatus;
}) {
  if (!item) return null;
  const view = STATUS_TEXT[item.status] ?? STATUS_TEXT.unknown;
  const configured = item.configured || "—";
  const runtime = item.runtime || "—";
  const detail = [`配置值：${configured}`, `实际生效值：${runtime}`, item.note]
    .filter(Boolean)
    .join(" ｜ ");

  return (
    <Tooltip title={detail}>
      <Tag color={view.color} icon={view.icon}>
        {view.text}
        <span style={{ marginLeft: 6, opacity: 0.85, fontFamily: "monospace" }}>
          {configured} / {runtime}
        </span>
      </Tag>
    </Tooltip>
  );
}
