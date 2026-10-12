/**
 * Docker 配置页顶部的实际生效状态提示条。
 *
 * 解决两个场景：
 *   · 引擎读不到实际状态（未安装 / 未运行）—— 明确告知下方开关只是配置意图；
 *   · 存在「已写入 daemon.json 但未生效」的项 —— 列出是哪些项、值差在哪，
 *     引导用户重启 Docker。
 * 无异常时不渲染（不占用视线）。
 */
import { Alert } from "antd";
import { WarningOutlined } from "@ant-design/icons";
import type { DockerDaemonStatus } from "@/types/docker/response";

export default function DaemonStatusAlert({
  status,
}: {
  status?: DockerDaemonStatus | null;
}) {
  if (!status) return null;
  if (!status.available) {
    return (
      <Alert
        type="warning"
        showIcon
        icon={<WarningOutlined />}
        style={{ marginBottom: 12 }}
        message="无法获取 Docker 实际生效状态"
        description={
          status.note ||
          "Docker 引擎未就绪（可能未安装或未运行），下方开关仅表示 daemon.json 中的配置意图，无法判断是否已生效。"
        }
      />
    );
  }
  const pending =
    status.items?.filter((it) => it.status === "pending_restart") ?? [];
  if (pending.length === 0) return null;
  return (
    <Alert
      type="warning"
      showIcon
      icon={<WarningOutlined />}
      style={{ marginBottom: 12 }}
      message={`有 ${pending.length} 项配置已写入 daemon.json，但尚未生效`}
      description={
        "涉及：" +
        pending
          .map(
            (it) => `${it.key}（配置 ${it.configured} / 实际 ${it.runtime}）`,
          )
          .join("、") +
        "。修改 daemon.json 后需重启 Docker 守护进程才会生效。"
      }
    />
  );
}
