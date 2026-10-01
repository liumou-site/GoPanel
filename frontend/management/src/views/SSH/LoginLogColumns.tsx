/** SSH 登录日志列定义 */

import { Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { SSHLoginRecord } from "@/types/ssh/response";
import { formatDateTime } from "@/utils/format";
import "./ssh.css";

/** 登录方式展示映射 */
export const methodLabel: Record<string, string> = {
  password: "密码",
  publickey: "公钥",
  "keyboard-interactive": "交互式",
  invalid: "无效用户",
  session: "会话",
};

export const LoginLogColumns: ColumnsType<SSHLoginRecord> = [
  {
    title: "时间",
    dataIndex: "time",
    width: 180,
    render: (value: number, record) =>
      record.time_text || formatDateTime(value),
  },
  {
    title: "结果",
    dataIndex: "success",
    width: 90,
    render: (value: boolean) => (
      <Tag color={value ? "green" : "red"}>{value ? "成功" : "失败"}</Tag>
    ),
  },
  {
    title: "账号",
    dataIndex: "user",
    width: 140,
    render: (value: string) => value || "-",
  },
  {
    title: "来源 IP",
    dataIndex: "ip",
    width: 180,
    render: (value: string, record) => (
      <Space size={4}>
        <Typography.Text className="ssh-mono">{value || "-"}</Typography.Text>
        {record.port && (
          <Typography.Text type="secondary">:{record.port}</Typography.Text>
        )}
      </Space>
    ),
  },
  {
    title: "方式",
    dataIndex: "method",
    width: 110,
    render: (value: string) => methodLabel[value] || value || "-",
  },
  {
    title: "来源",
    dataIndex: "source",
    width: 110,
    render: (value: string, record) => (
      <Tooltip title={record.raw}>
        <Tag>{record.tty || value}</Tag>
      </Tooltip>
    ),
  },
  {
    title: "终端 / PID",
    key: "tty",
    width: 140,
    render: (_: unknown, record) => (
      <Typography.Text type="secondary" className="ssh-mono">
        {[record.tty, record.pid].filter(Boolean).join(" / ") || "-"}
      </Typography.Text>
    ),
  },
];
