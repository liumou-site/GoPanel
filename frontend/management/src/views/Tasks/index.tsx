/** 任务中心：后台任务列表（应用安装等）与实时日志查看 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Drawer,
  Input,
  Popconfirm,
  Progress,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { deleteTask, getTaskDetail, getTaskList } from "@/api/task";
import { useTaskStop } from "@/hooks/useTaskStop";
import type { TaskItem, TaskStatus } from "@/types/task/response";
import { StatusTag, TYPE_NAMES } from "./TaskTags";
import { reportError } from "@/utils/error";
import { formatDateTime } from "@/utils/format";
import "./tasks.css";

export default function ManagerTasks() {
  const [rows, setRows] = useState<TaskItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [status, setStatus] = useState<string | undefined>();
  const [type, setType] = useState<string | undefined>();
  const [keyword, setKeyword] = useState("");
  const [logTask, setLogTask] = useState<TaskItem | null>(null);
  const [logVisible, setLogVisible] = useState(false);
  const logTimerRef = useRef<ReturnType<typeof setInterval> | undefined>(
    undefined,
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getTaskList({
        type,
        status,
        keyword: keyword || undefined,
        page: 1,
        size: 50,
      });
      setRows(res.list || []);
    } catch (err) {
      message.error(reportError(err, "加载任务列表失败"));
    } finally {
      setLoading(false);
    }
  }, [type, status, keyword]);

  useEffect(() => {
    load();
  }, [load]);

  // 存在运行中任务时自动刷新列表；全部结束后停止
  useEffect(() => {
    const hasRunning = rows.some((r) => r.status === "running");
    if (!hasRunning) {
      return;
    }
    const timer = setInterval(load, 3000);
    return () => clearInterval(timer);
  }, [rows, load]);

  // 日志抽屉：打开即拉详情（列表接口不含日志正文），运行中任务再由下方轮询刷新
  const openLogs = useCallback((task: TaskItem) => {
    setLogTask(task);
    setLogVisible(true);
    if (!task.id) {
      return;
    }
    getTaskDetail(task.id)
      .then((detail) => setLogTask(detail))
      .catch(() => undefined);
  }, []);
  useEffect(() => {
    clearInterval(logTimerRef.current);
    if (logVisible && logTask?.status === "running" && logTask.id) {
      logTimerRef.current = setInterval(async () => {
        try {
          const detail = await getTaskDetail(logTask.id);
          setLogTask(detail);
        } catch {
          // 忽略单次刷新失败
        }
      }, 3000);
    }
    return () => clearInterval(logTimerRef.current);
  }, [logVisible, logTask]);

  const { stopping, cancel, forceStop } = useTaskStop(load);

  const handleDelete = async (task: TaskItem) => {
    try {
      await deleteTask(task.id);
      message.success("已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<TaskItem> = [
    {
      title: "任务",
      dataIndex: "name",
      ellipsis: true,
      render: (v: string, record) => (
        <Tooltip title="点击查看任务详情与日志">
          <Button type="link" size="small" onClick={() => openLogs(record)}>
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
        <Space direction="vertical" size={0} style={{ width: "100%" }}>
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
      width: 210,
      render: (_, record) => (
        <Space size={4}>
          {record.status === "running" && (
            <Popconfirm
              title="取消该任务？将在当前步骤结束后停止。"
              onConfirm={() => cancel(record.id)}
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
              onConfirm={() => forceStop(record.id)}
            >
              <Button type="link" size="small" danger loading={stopping}>
                强制终止
              </Button>
            </Popconfirm>
          )}
          {record.status !== "running" && (
            <Popconfirm
              title="删除该任务记录？"
              onConfirm={() => handleDelete(record)}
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

  return (
    <div>
      <PageTitle title="任务中心" />
      <div className="task-toolbar">
        <Space wrap>
          <Input
            prefix={<SearchOutlined />}
            placeholder="按任务名筛选"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={load}
            style={{ width: 220 }}
            allowClear
          />
          <Select
            placeholder="类型"
            value={type}
            onChange={setType}
            style={{ width: 130 }}
            allowClear
            options={Object.entries(TYPE_NAMES).map(([value, label]) => ({
              value,
              label,
            }))}
          />
          <Select
            placeholder="状态"
            value={status}
            onChange={setStatus}
            style={{ width: 130 }}
            allowClear
            options={[
              { value: "running", label: "执行中" },
              { value: "success", label: "成功" },
              { value: "failed", label: "失败" },
              { value: "canceled", label: "已取消" },
            ]}
          />
          <Button onClick={load} icon={<ReloadOutlined />}>
            刷新
          </Button>
        </Space>
      </div>
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        pagination={false}
      />
      <Drawer
        title={logTask ? `任务日志：${logTask.name}` : "任务日志"}
        width={720}
        open={logVisible}
        onClose={() => setLogVisible(false)}
        destroyOnHidden
        extra={
          logTask?.status === "running" ? (
            <Space>
              <Tag color="processing">执行中（日志自动刷新）</Tag>
              <Button
                size="small"
                loading={stopping}
                onClick={() => cancel(logTask.id)}
              >
                取消
              </Button>
              {logTask.force_stop && (
                <Button
                  size="small"
                  danger
                  loading={stopping}
                  onClick={() => forceStop(logTask.id)}
                >
                  强制终止
                </Button>
              )}
            </Space>
          ) : null
        }
      >
        {logTask && (
          <>
            <Space direction="vertical" size={8} style={{ width: "100%" }}>
              <Space wrap>
                <StatusTag status={logTask.status} />
                {logTask.status === "running" && (
                  <Progress
                    percent={logTask.progress}
                    size="small"
                    style={{ width: 200 }}
                  />
                )}
                {logTask.current_step && <Tag>{logTask.current_step}</Tag>}
              </Space>
              {logTask.status === "success" && logTask.result && (
                <div className="task-result">{logTask.result}</div>
              )}
              {logTask.error_msg && (
                <div className="task-error">{logTask.error_msg}</div>
              )}
              <pre className="task-logs">{logTask.logs || "暂无日志"}</pre>
            </Space>
          </>
        )}
      </Drawer>
    </div>
  );
}
