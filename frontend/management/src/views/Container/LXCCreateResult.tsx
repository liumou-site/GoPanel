/** 创建弹窗的预检展示部件（错误 / 提示 / 计划）。创建结果由后台任务日志承载。 */
import { Alert, Button, Typography } from "antd";
import type { LXCPreflightResult } from "@/types/container/lxc_image";

/** 预检条目按级别渲染。 */
export function PreflightPanel({
  pre,
  onRepairNetwork,
}: {
  pre: LXCPreflightResult | null;
  onRepairNetwork?: () => void | Promise<void>;
}) {
  if (!pre) return null;
  const errors = pre.items.filter((i) => i.level === "error");
  const warnings = pre.items.filter((i) => i.level === "warning");
  const infos = pre.items.filter((i) => i.level === "info");
  const networkPending =
    pre.plan.link_type !== "macvlan" &&
    warnings.some((i) => i.key === "network_ready" || i.key === "bridge");
  return (
    <>
      {errors.length > 0 ? (
        <Alert
          type="error"
          showIcon
          title="预检未通过，请先修正"
          description={errors
            .map((i) => `${i.message}：${i.detail ?? ""}`)
            .join("；")}
          style={{ marginBottom: 12 }}
        />
      ) : null}
      {warnings.length > 0 ? (
        <Alert
          type="warning"
          showIcon
          title="预检提示"
          description={warnings
            .map((i) => `${i.message}：${i.detail ?? ""}`)
            .join("；")}
          style={{ marginBottom: 12 }}
          action={
            networkPending && onRepairNetwork ? (
              <Button size="small" onClick={onRepairNetwork}>
                修复网络
              </Button>
            ) : undefined
          }
        />
      ) : null}
      {infos.map((i) => (
        <Typography.Text
          key={i.key}
          type="secondary"
          style={{ display: "block", marginBottom: 8 }}
        >
          {i.message}：{i.detail}
        </Typography.Text>
      ))}
    </>
  );
}
