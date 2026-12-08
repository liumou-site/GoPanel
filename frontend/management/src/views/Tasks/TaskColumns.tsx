/** 任务中心表格列定义（自 index.tsx 拆分） */
import { Button, Popconfirm, Progress, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { TaskItem, TaskStatus } from "@/types/task/response";
import { formatDateTime } from "@/utils/format";
import TaskDuration from "@/components/TaskDuration";
import { StatusTag, TYPE_NAMES } from "./TaskTags";

/** 列所需的外部动作：日志查看 / 取消 / 强制终止 / 删除 */
export function TaskColumns(opts: {
  stopping: boolean;
  onLogs: (task: TaskItem) => void;
  onCancel: (id: string) => void;
  onForceStop: (id: string) => void;
  onDelete: (task: TaskItem) => void;
  onDownload: (task: TaskItem) => void;
}): ColumnsType<TaskItem> {
  const { stopping, onLogs, onCancel, onForceStop, onDelete, onDownload } =
    opts;
  return [
    {
      title: "任务",
      dataIndex: "name",
      ellipsis: true,
      render: (v: string, record) => (
        <Tooltip title="点击查看任务详情与日志">
          <Button type="link" size="small" onClick={() => onLogs(record)}>
            {v}
          </Button>
        </Tooltip>
      ),
    },
    {
      title: "类型",
      dataIndex: "type",
      width: 100,
      render: (v: string) => TYPE_NAMES[v] || v,
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 110,
      render: (v: TaskStatus) => <StatusTag status={v} />,
    },
    {
      title: "进度",
      dataIndex: "progress",
      width: 160,
      render: (v: number, record) => (
        <Space orientation="vertical" size={0} style={{ width: "100%" }}>
          {record.status === "running" ? (
            <Progress percent={v} size="small" status="active" />
          ) : (
            <Tag>{v}%</Tag>
          )}
          <Tooltip title={record.current_step}>
            <span className="task-step">{record.current_step || "-"}</span>
          </Tooltip>
        </Space>
      ),
    },
    {
      title: "耗时",
      key: "duration",
      width: 150,
      render: (_, record) => (
        <TaskDuration task={record} className="task-duration" />
      ),
    },
    {
      title: "结果",
      dataIndex: "error_msg",
      ellipsis: true,
      render: (v: string, record) =>
        (record.status === "success" ? record.result : v) || "-",
    },
    {
      title: "创建时间",
      dataIndex: "created",
      width: 170,
      render: (v: number) => (v ? formatDateTime(v * 1000) : "-"),
    },
    {
      title: "操作",
      width: 260,
      render: (_, record) => (
        <Space size={4}>
          {record.status === "running" && (
            <Popconfirm
              title="取消该任务？将在当前步骤结束后停止。"
              onConfirm={() => onCancel(record.id)}
            >
              <Button type="link" size="small" loading={stopping}>
                取消
              </Button>
            </Popconfirm>
          )}
          {record.status === "running" && record.force_stop && (
            <Popconfirm
              title="强制终止该任务？"
              description="正在执行的外部命令（拉镜像 / 启动容器）会被立即结束，可能留下未完成的中间状态，可重新安装。"
              okText="强制终止"
              okButtonProps={{ danger: true }}
              onConfirm={() => onForceStop(record.id)}
            >
              <Button type="link" size="small" danger loading={stopping}>
                强制终止
              </Button>
            </Popconfirm>
          )}
          {record.status === "success" &&
            record.artifact_expires_at &&
            record.artifact_expires_at * 1000 > Date.now() && (
              <Button
                type="link"
                size="small"
                onClick={() => onDownload(record)}
              >
                下载
              </Button>
            )}
          {record.status !== "running" && (
            <Popconfirm
              title="删除该任务记录？"
              onConfirm={() => onDelete(record)}
            >
              <Button type="link" size="small" danger>
                删除
              </Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];
}
