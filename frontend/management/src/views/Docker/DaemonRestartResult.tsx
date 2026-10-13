/**
 * 安全重启结果的呈现（步骤 / 结论 / 报告 / 服务日志）。
 *
 * 从 DaemonRestartModal 拆出：确认弹窗回答「要不要重启」，这里回答
 * 「重启之后到底怎么样了」——两种结果的排版、配色与用户动作完全不同
 * （成功只需一眼，失败要能查线索），放在一起会让两边都写不清楚。
 *
 * 四种状态对应四种现场，文案不共用：
 * - success    重启成功；
 * - precheck_failed  配置语法不对，**没动** Docker（用户去改配置即可）；
 * - restored   新配置起不来，已还原旧配置并恢复（Docker 现在是好的）；
 * - failed     还原后仍起不来（红色告警：可能得手工登录服务器）。
 */
import { Alert, Collapse, Typography } from "antd";
import type { DockerDaemonRestartResult } from "@/types/docker/response";

/** 状态 → 结果横幅的语义类型 */
const BANNER_TYPE: Record<
  DockerDaemonRestartResult["status"],
  "success" | "warning" | "error" | "info"
> = {
  success: "success",
  restored: "warning",
  failed: "error",
  precheck_failed: "warning",
};

/** 状态 → 横幅标题 */
const BANNER_TITLE: Record<DockerDaemonRestartResult["status"], string> = {
  success: "Docker 已重启",
  restored: "重启失败，已还原并恢复",
  failed: "重启失败，且未能恢复",
  precheck_failed: "配置预检未通过，未重启",
};

export default function DaemonRestartResult({
  result,
}: {
  result: DockerDaemonRestartResult;
}) {
  const logs = result.logs;
  const logText = logs?.lines?.trim()
    ? logs.lines
    : logs?.note || "未读取到 Docker 服务日志";

  return (
    <div className="daemon-restart-result">
      <Alert
        type={BANNER_TYPE[result.status] ?? "info"}
        showIcon
        message={BANNER_TITLE[result.status] ?? "重启结果"}
        description={
          <div>
            <div>{result.summary}</div>
            {result.must_know && (
              <div style={{ marginTop: 4, fontWeight: 600 }}>
                请尽快确认服务器上 Docker 的状态（可能需要登录服务器手工排查）。
              </div>
            )}
            {result.backup_path && (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                配置备份：{result.backup_path}
              </Typography.Text>
            )}
          </div>
        }
      />

      {(result.advisories?.length ?? 0) > 0 && (
        <Alert
          type="info"
          showIcon
          style={{ marginTop: 8 }}
          message="配置提醒（不影响本次重启）"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {result.advisories?.map((a) => (
                <li key={a}>{a}</li>
              ))}
            </ul>
          }
        />
      )}

      <Collapse
        ghost
        style={{ marginTop: 8 }}
        defaultActiveKey={result.status === "success" ? [] : ["steps"]}
        items={[
          {
            key: "steps",
            label: `执行步骤（${result.steps.length} 步）`,
            children: (
              <ul className="daemon-restart-steps">
                {result.steps.map((s, i) => (
                  <li key={`${s.name}-${i}`}>
                    <Typography.Text type={s.ok ? "success" : "danger"}>
                      {s.ok ? "✔" : "✘"}
                    </Typography.Text>{" "}
                    {s.name}
                    <Typography.Text type="secondary">
                      （{s.elapsed_seconds} 秒）
                    </Typography.Text>
                    {s.detail && (
                      <div className="daemon-restart-step-detail">
                        {s.detail}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            ),
          },
          {
            key: "logs",
            label: `Docker 服务日志（最近 ${logs?.line_count ?? 0} 条${
              logs?.source ? `，来源 ${logs.source}` : ""
            }）`,
            children: <pre className="daemon-restart-logs">{logText}</pre>,
          },
          {
            key: "report",
            label: "完整报告（可复制）",
            children: (
              <pre className="daemon-restart-logs">{result.report}</pre>
            ),
          },
        ]}
      />
    </div>
  );
}
