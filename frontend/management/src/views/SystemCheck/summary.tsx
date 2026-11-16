/** 体检摘要卡：结论 + 分级计数 + 重新体检入口 */

import { Badge, Button, Card, Space, Statistic, Tooltip } from "antd";
import {
  CheckCircleTwoTone,
  ReloadOutlined,
  WarningTwoTone,
} from "@ant-design/icons";
import type { SystemCheckReport } from "@/types/system/response";
import { useStatusColors } from "@/hooks/useStatusColors";

interface CheckSummaryProps {
  report: SystemCheckReport | null;
  loading: boolean;
  onRecheck: () => void;
}

/** 等级计数徽标：圆点走设计系统状态色（Badge 面状元素，明暗同值） */
const levelMeta = [
  { key: "error", label: "必须处理", color: "var(--danger)" },
  { key: "warning", label: "建议处理", color: "var(--warning)" },
  { key: "info", label: "提示", color: "var(--accent)" },
] as const;

export default function CheckSummary({
  report,
  loading,
  onRecheck,
}: CheckSummaryProps) {
  // TwoTone 图标的着色走 SVG 属性，不吃 CSS 变量，因此取主题 token 真值
  const { success, warning } = useStatusColors();
  return (
    <Card
      size="small"
      loading={loading && !report}
      className="check-summary"
      extra={
        <Tooltip title="忽略服务端 30 秒缓存，重新采集">
          <Button
            icon={<ReloadOutlined />}
            onClick={onRecheck}
            loading={loading}
          >
            重新体检
          </Button>
        </Tooltip>
      }
    >
      <Space size="large" wrap align="center">
        <Space size="small" align="center">
          {report?.healthy ? (
            <CheckCircleTwoTone
              twoToneColor={success}
              style={{ fontSize: 22 }}
            />
          ) : (
            <WarningTwoTone twoToneColor={warning} style={{ fontSize: 22 }} />
          )}
          <span className="check-verdict">
            {report
              ? report.unsupported
                ? "当前系统不支持体检"
                : report.healthy
                  ? "体检通过，未发现问题"
                  : "发现需要关注的问题"
              : "尚未取得体检结果"}
          </span>
        </Space>
        {levelMeta.map((meta) => (
          <Statistic
            key={meta.key}
            title={<Badge color={meta.color} text={meta.label} />}
            value={report ? report[meta.key] : 0}
            styles={{ content: { fontSize: 20 } }}
          />
        ))}
        <Space orientation="vertical" size={0}>
          <span className="check-meta">主机：{report?.hostname || "-"}</span>
          <span className="check-meta">
            采集于：
            {report?.collected_at
              ? new Date(report.collected_at).toLocaleString()
              : "-"}
          </span>
        </Space>
      </Space>
    </Card>
  );
}
