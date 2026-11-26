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
import { Space, Tag, Tooltip } from "antd";
import {
  CheckCircleOutlined,
  ClockCircleOutlined,
  QuestionCircleOutlined,
  StopOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import type { DockerDaemonItemStatus } from "@/types/container/response";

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

  // 版本「不支持」的项只展示版本结论：此时「已生效 / 待重启」没有意义，
  // 用户真正要知道的是「这项在当前版本上根本不能用」。已废弃仍可用，
  // 因此它的值对照照常展示，只在后面补一个提醒标记。
  if (item.applicable === false) {
    return (
      <Tooltip title={item.note || "当前 Docker 版本不支持该配置项"}>
        <Tag color="error" icon={<StopOutlined />}>
          版本不支持
          {item.min_version ? `（需 ${item.min_version}+）` : ""}
        </Tag>
      </Tooltip>
    );
  }

  const view = STATUS_TEXT[item.status] ?? STATUS_TEXT.unknown;
  const configured = item.configured || "—";
  const runtime = item.runtime || "—";
  const detail = [`配置值：${configured}`, `实际生效值：${runtime}`, item.note]
    .filter(Boolean)
    .join(" ｜ ");

  return (
    <Space size={4}>
      <Tooltip title={detail}>
        <Tag color={view.color} icon={view.icon}>
          {view.text}
          <span
            style={{ marginLeft: 6, opacity: 0.85, fontFamily: "monospace" }}
          >
            {configured} / {runtime}
          </span>
        </Tag>
      </Tooltip>
      {item.deprecated ? (
        <Tooltip
          title={item.note || "该配置项在当前版本已废弃，仍可用但不建议"}
        >
          <Tag color="warning" icon={<WarningOutlined />}>
            已废弃
          </Tag>
        </Tooltip>
      ) : null}
    </Space>
  );
}
