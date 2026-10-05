/** 定时任务列表列定义（来源 / 执行用户 / 调度 / 命令 / 备注 / 状态 / 操作） */

import {
  Button,
  Popconfirm,
  Space,
  Switch,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type { CronJob } from "@/types/cron/response";

/** 类型标签文案 */
function typeLabel(type: string): string {
  if (type === "user") return "用户";
  if (type === "system") return "系统";
  return "cron.d";
}

/** 类型标签颜色 */
function typeColor(type: string): string {
  return type === "user" ? "blue" : "purple";
}

interface CronColumnsProps {
  toggling: string; /** 正在启停中的任务 ID */
  onEdit: (record: CronJob) => void; /** 编辑回调 */
  onToggle: (record: CronJob, enabled: boolean) => void; /** 启停回调 */
  onDelete: (record: CronJob) => void; /** 删除回调 */
}

export function cronColumns({
  toggling,
  onEdit,
  onToggle,
  onDelete,
}: CronColumnsProps): ColumnsType<CronJob> {
  return [
    {
      title: "来源",
      dataIndex: "source",
      width: 220,
      render: (value: string, record) => (
        <Tooltip title={value}>
          <Tag color={typeColor(record.type)}>{typeLabel(record.type)}</Tag>
          <Typography.Text className="pm-mono" style={{ fontSize: 12 }}>
            {record.type === "user"
              ? `crontab: ${record.user}`
              : value.replace("/etc/", "")}
          </Typography.Text>
        </Tooltip>
      ),
    },
    {
      title: "执行用户",
      dataIndex: "user",
      width: 110,
    },
    {
      title: "调度表达式",
      dataIndex: "schedule",
      width: 150,
      render: (value: string) => (
        <Typography.Text className="pm-mono" copyable>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "命令",
      dataIndex: "command",
      ellipsis: true,
      render: (value: string) => (
        <Typography.Text className="pm-mono" style={{ fontSize: 12 }}>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "备注",
      dataIndex: "remark",
      width: 160,
      ellipsis: true,
      render: (value: string) => value || "-",
    },
    {
      title: "状态",
      dataIndex: "enabled",
      width: 90,
      render: (enabled: boolean, record) => (
        <Switch
          size="small"
          checked={enabled}
          checkedChildren="启用"
          unCheckedChildren="禁用"
          loading={toggling === record.id}
          onChange={(checked) => onToggle(record, checked)}
        />
      ),
    },
    {
      title: "操作",
      key: "action",
      width: 150,
      render: (_: unknown, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="删除该定时任务？"
            description="整行移除，删除后不可恢复"
            onConfirm={() => onDelete(record)}
          >
            <Button type="link" danger size="small" icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
