/** 任务中心：后台任务列表（应用安装等）与实时日志查看 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Drawer,
  Input,
  Progress,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import {
  deleteTask,
  getTaskDetail,
  getTaskList,
  getTaskLogs,
} from "@/api/task";
import { useTaskStop } from "@/hooks/useTaskStop";
import type { TaskItem } from "@/types/task/response";
import { StatusTag, TYPE_NAMES } from "./TaskTags";
import { TaskColumns } from "./TaskColumns";
import { reportError } from "@/utils/error";
import "./tasks.css";

export default function ManagerTasks() {
  const [rows, setRows] = useState<TaskItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [status, setStatus] = useState<string | undefined>();
  const [type, setType] = useState<string | undefined>();
  const [keyword, setKeyword] = useState("");
  const [logTask, setLogTask] = useState<TaskItem | null>(null);
  // 日志文本单独存放：来自任务日志文件（/tasks/:id/logs），
  // 与任务状态（任务行）分开刷新
  const [logText, setLogText] = useState("");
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
    setLogText("");
    setLogVisible(true);
    if (!task.id) {
      return;
    }
    // 列表行里的 logs 是空的（列表接口不返回日志），这里按需拉一次详情补状态
    getTaskDetail(task.id)
      .then((detail) => setLogTask(detail))
      .catch(() => undefined);
    getTaskLogs(task.id)
      .then((resp) => setLogText(resp.logs ?? ""))
      .catch(() => undefined);
  }, []);
  useEffect(() => {
    clearInterval(logTimerRef.current);
    if (logVisible && logTask?.status === "running" && logTask.id) {
      logTimerRef.current = setInterval(async () => {
        try {
          // 日志读文件、状态读任务行，分开刷新：日志长起来也不拖慢状态
          const [detail, logResp] = await Promise.all([
            getTaskDetail(logTask.id),
            getTaskLogs(logTask.id),
          ]);
          setLogTask(detail);
          setLogText(logResp.logs ?? "");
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

  const columns = TaskColumns({
    stopping,
    onLogs: openLogs,
    onCancel: cancel,
    onForceStop: forceStop,
    onDelete: handleDelete,
  });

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
            <pre className="task-logs">{logText || "暂无日志"}</pre>
          </Space>
        )}
      </Drawer>
    </div>
  );
}
