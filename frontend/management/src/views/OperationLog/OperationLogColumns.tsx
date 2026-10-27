/** 操作日志列定义 */

import { Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { OperationLogItem } from "@/types/manager/settings/operation_log";
import type { OperationLogMeta } from "@/types/manager/settings/operation_log";
import { formatDateTime } from "@/utils/format";
import {
  actionLabel,
  categoryColor,
  categoryLabel,
} from "@/hooks/useOperationLog";

const { Text } = Typography;

export function OperationLogColumns(
  meta: OperationLogMeta | null,
): ColumnsType<OperationLogItem> {
  return [
    {
      title: "时间",
      dataIndex: "created",
      width: 170,
      render: (v: number) => formatDateTime(v * 1000),
    },
    {
      title: "分类",
      dataIndex: "category",
      width: 100,
      render: (v: string) => (
        <Tag color={categoryColor(v)}>{categoryLabel(v, meta)}</Tag>
      ),
    },
    {
      title: "动作",
      dataIndex: "action",
      width: 120,
      render: (v: string) => actionLabel(v, meta),
    },
    {
      title: "账号",
      dataIndex: "username",
      width: 120,
      render: (v: string) => v || <Text type="secondary">匿名</Text>,
    },
    {
      title: "来源 IP",
      dataIndex: "ip_address",
      width: 140,
      render: (v: string) => v || "-",
    },
    {
      title: "操作",
      dataIndex: "path",
      ellipsis: true,
      render: (v: string, record: OperationLogItem) => (
        <Tooltip
          title={`${record.method} ${v}${record.message ? ` — ${record.message}` : ""}`}
        >
          <span>
            <Text code>{record.method}</Text> {v}
          </span>
        </Tooltip>
      ),
    },
    {
      title: "结果",
      dataIndex: "status",
      width: 150,
      render: (v: number, record: OperationLogItem) => (
        <Tooltip title={record.message || "成功"}>
          <Tag color={record.success === "Y" ? "success" : "error"}>
            {v} {record.success === "Y" ? "成功" : "失败"}
          </Tag>
        </Tooltip>
      ),
    },
    {
      title: "耗时",
      dataIndex: "cost_ms",
      width: 90,
      render: (v: number) => (v > 0 ? `${v} ms` : "-"),
    },
  ];
}
