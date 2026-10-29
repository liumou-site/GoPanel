/** 体检摘要卡：结论 + 分级计数 + 重新体检入口 */

import { Badge, Button, Card, Space, Statistic, Tooltip } from "antd";
import {
  CheckCircleTwoTone,
  ReloadOutlined,
  WarningTwoTone,
} from "@ant-design/icons";
import type { SystemCheckReport } from "@/types/system/response";

interface CheckSummaryProps {
  report: SystemCheckReport | null;
  loading: boolean;
  onRecheck: () => void;
}

const levelMeta = [
  { key: "error", label: "必须处理", color: "#cf1322" },
  { key: "warning", label: "建议处理", color: "#d46b08" },
  { key: "info", label: "提示", color: "#0958d9" },
] as const;

export default function CheckSummary({
  report,
  loading,
  onRecheck,
}: CheckSummaryProps) {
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
              twoToneColor="#52c41a"
              style={{ fontSize: 22 }}
            />
          ) : (
            <WarningTwoTone twoToneColor="#faad14" style={{ fontSize: 22 }} />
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
            valueStyle={{ fontSize: 20 }}
          />
        ))}
        <Space direction="vertical" size={0}>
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
