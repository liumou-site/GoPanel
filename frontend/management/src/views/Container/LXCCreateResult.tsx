/** 创建弹窗的展示部件：预检条目（错误/提示/计划）与创建结果（步骤 + 启动日志）。 */
import { Alert, Button, List, Space, Tag, Typography } from "antd";
import type {
  LXCCreateContainerResult,
  LXCPreflightResult,
} from "@/types/container/lxc_image";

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

/** 创建结果：步骤 + 启动日志。 */
export function ResultPanel({ result }: { result: LXCCreateContainerResult }) {
  return (
    <div style={{ marginBottom: 12 }}>
      <Alert
        type={result.start_error ? "warning" : "success"}
        showIcon
        title={
          result.start_error
            ? "容器已创建，但启动未成功"
            : `容器 ${result.name} 已创建${result.started ? "并启动" : ""}`
        }
        description={
          result.start_error
            ? result.start_error
            : `ID：${result.container_id ? `#${result.container_id}` : "-"}${
                result.ips?.length
                  ? ` · IP：${result.ips.join("、")}`
                  : " · 未获取到 IP（DHCP 可能需要稍等）"
              }`
        }
        style={{ marginBottom: 8 }}
      />
      <List
        size="small"
        dataSource={result.steps ?? []}
        renderItem={(step) => (
          <List.Item>
            <Space>
              <Tag
                color={
                  step.status === "failed"
                    ? "red"
                    : step.status === "skipped"
                      ? "default"
                      : "green"
                }
              >
                {step.status === "failed"
                  ? "失败"
                  : step.status === "skipped"
                    ? "跳过"
                    : "完成"}
              </Tag>
              <span>{step.label}</span>
              {step.detail ? (
                <Typography.Text type="secondary">
                  {step.detail}
                </Typography.Text>
              ) : null}
            </Space>
          </List.Item>
        )}
      />
      {result.log_tail ? (
        <pre
          style={{
            maxHeight: 160,
            overflow: "auto",
            fontSize: 12,
            background: "rgba(0,0,0,0.04)",
            padding: 8,
            marginTop: 8,
          }}
        >
          {result.log_tail}
        </pre>
      ) : null}
    </div>
  );
}
