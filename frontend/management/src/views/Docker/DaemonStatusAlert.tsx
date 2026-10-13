/**
 * Docker 配置页顶部的实际生效状态提示条。
 *
 * 解决两个场景：
 *   · 引擎读不到实际状态（未安装 / 未运行）—— 明确告知下方开关只是配置意图；
 *   · 存在「已写入 daemon.json 但未生效」的项 —— 列出是哪些项、**配置值与
 *     实际值分别是多少**，引导用户重启 Docker。
 *
 * 摘要里必须写值：只写「3 项未生效」用户还得往下翻表才知道差在哪，
 * 而这一栏正是为了省掉那次翻找。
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
        message="无法获取 Docker 实际生效值"
        description={
          status.note ||
          "Docker 引擎未就绪（可能未安装或未运行），下方表单只会写入 daemon.json；配置文件里写了什么不代表 Docker 已经在用。"
        }
      />
    );
  }
  const pending = (status.items ?? []).filter(
    (it) => it.status === "pending_restart",
  );
  if (pending.length === 0) return null;
  return (
    <Alert
      type="warning"
      showIcon
      icon={<WarningOutlined />}
      style={{ marginBottom: 12 }}
      message={`有 ${pending.length} 项配置已写入 daemon.json，但 Docker 还在用旧值`}
      description={
        <div>
          {pending.map((it) => (
            <div key={it.key}>
              {it.label || it.key}：配置值 <b>{it.configured || "—"}</b> ／
              当前生效值 <b>{it.runtime || "—"}</b>
            </div>
          ))}
          <div style={{ marginTop: 4 }}>
            修改 daemon.json 后需重启 Docker 守护进程才会生效。
          </div>
        </div>
      }
    />
  );
}
