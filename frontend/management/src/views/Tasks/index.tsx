/** 任务中心：后台任务列表（服务端分页）与实时日志查看 */
import { useCallback, useEffect, useState } from "react";
import { Button, Input, Select, Space, Table, message } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { deleteTask, downloadTaskArtifact, getTaskList } from "@/api/task";
import { useTaskStop } from "@/hooks/useTaskStop";
import type { TaskItem } from "@/types/task/response";
import { TYPE_NAMES } from "./TaskTags";
import { TaskColumns } from "./TaskColumns";
import TaskLogDrawer from "./TaskLogDrawer";
import { reportError } from "@/utils/error";
import "./tasks.css";

export default function ManagerTasks() {
  const [rows, setRows] = useState<TaskItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [status, setStatus] = useState<string | undefined>();
  const [type, setType] = useState<string | undefined>();
  const [keyword, setKeyword] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [logTask, setLogTask] = useState<TaskItem | null>(null);
  const [logVisible, setLogVisible] = useState(false);

  /** 加载某一页；返回符合条件的总条数（删除后判断是否停在空页） */
  const load = useCallback(
    async (p = page, ps = pageSize): Promise<number> => {
      setLoading(true);
      try {
        const res = await getTaskList({
          type,
          status,
          keyword: keyword || undefined,
          page: p,
          size: ps,
        });
        setRows(res.items || []);
        setTotal(res.total || 0);
        return res.total || 0;
      } catch (err) {
        message.error(reportError(err, "加载任务列表失败"));
        return 0;
      } finally {
        setLoading(false);
      }
    },
    [keyword, page, pageSize, status, type],
  );

  // 筛选变化回到第一页（分页由 load 的入参控制，避免读到旧页码）
  useEffect(() => {
    setPage(1);
    void load(1, pageSize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [type, status, keyword]);

  // 存在运行中任务时自动刷新当前页；全部结束后停止
  useEffect(() => {
    if (!rows.some((r) => r.status === "running")) return;
    const timer = setInterval(() => {
      // 页面在后台时不轮询，避免无意义的请求与状态更新
      if (!document.hidden) void load();
    }, 3000);
    return () => clearInterval(timer);
  }, [rows, load]);

  /** 重载当前页；数据变少导致超出末页时回退到最后一页 */
  const reload = useCallback(async () => {
    const count = await load(page, pageSize);
    const pages = Math.max(1, Math.ceil(count / pageSize));
    if (page > pages) {
      setPage(pages);
      await load(pages, pageSize);
    }
  }, [load, page, pageSize]);

  const { stopping, cancel, forceStop } = useTaskStop(() => void reload());

  const openLogs = useCallback((task: TaskItem) => {
    setLogTask(task);
    setLogVisible(true);
  }, []);

  const handleDownload = async (task: TaskItem) => {
    try {
      await downloadTaskArtifact(task.id);
    } catch (err) {
      message.error(reportError(err, "下载失败"));
    }
  };

  const handleDelete = async (task: TaskItem) => {
    try {
      await deleteTask(task.id);
      message.success("已删除");
      await reload();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns = TaskColumns({
    stopping,
    onLogs: openLogs,
    onCancel: (id) => void cancel(id),
    onForceStop: (id) => void forceStop(id),
    onDelete: (task) => void handleDelete(task),
    onDownload: (task) => void handleDownload(task),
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
            onPressEnter={() => void load(1, pageSize)}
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
          <Button onClick={() => void load()} icon={<ReloadOutlined />}>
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
        pagination={{
          current: page,
          pageSize,
          total,
          showSizeChanger: true,
          showTotal: (t) => `共 ${t} 条`,
          onChange: (p, ps) => {
            setPage(p);
            setPageSize(ps);
            void load(p, ps);
          },
        }}
      />
      <TaskLogDrawer
        task={logTask}
        open={logVisible}
        onClose={() => setLogVisible(false)}
        stopping={stopping}
        onCancel={(id) => void cancel(id)}
        onForceStop={(id) => void forceStop(id)}
      />
    </div>
  );
}
