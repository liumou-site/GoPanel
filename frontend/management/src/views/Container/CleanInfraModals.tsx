/** Docker 容器 / 网络 / 卷清理弹窗：候选筛选 + 多选批量清理（对齐镜像清理交互）
 *
 * 清理转为后台任务：确认后立即返回 task_id 并交给上层弹出进度弹窗，
 * 请求不设超时，可随时在「任务中心」查看实时进度与释放空间汇总。
 *
 * 候选来源：若调用方已按列表页当前状态算好候选（`initialRows`），打开即展示、
 * **不再自动扫描**引擎 —— 列表已标明「未使用」，点清理再扫一遍既慢又可能与列表
 * 打架（引擎 hanging/残留引用会让候选为空）。需要最新状态时点「重新扫描」。
 */
import { useEffect, useRef, useState } from "react";
import { Alert, Button, Modal, Table, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  cleanDockerInfra,
  getDockerInfraCleanCandidates,
} from "@/api/container_clean";
import type {
  DockerInfraCleanItem,
  DockerInfraCleanKind,
} from "@/types/container/response";
import { reportError } from "@/utils/error";
import "./container.css";

/** 按类型渲染字节重（用量未知时显示 -） */
function formatSize(v: number): string {
  if (v < 0) return "-";
  return `${(v / 1024 / 1024).toFixed(1)} MB`;
}

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  kind: DockerInfraCleanKind; /** 清理对象：container 容器 / network 网络 / volume 卷（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  onTaskCreated: (
    taskId: string,
    title: string,
  ) => void; /** 清理任务创建回调（必填） */
  /**
   * 已知候选（取自列表页当前状态）：给了就直接展示、不自动扫描；
   * 为空（或没给）时沿用原来的「打开即查询」。
   */
  initialRows?: DockerInfraCleanItem[];
}

export default function CleanInfraModal({
  open,
  kind,
  onCancel,
  onTaskCreated,
  initialRows,
}: Props) {
  const [rows, setRows] = useState<DockerInfraCleanItem[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [cleaning, setCleaning] = useState(false);
  /** 候选是否来自引擎实时扫描（false = 列表页带入的现成结果） */
  const [scanned, setScanned] = useState(false);
  // 带入候选按 ref 读：避免父组件每次渲染新建数组导致 effect 反复触发
  const seedRef = useRef(initialRows);
  seedRef.current = initialRows;

  const isVolume = kind === "volume";
  const isContainer = kind === "container";
  const label = isContainer ? "停止的容器" : isVolume ? "卷" : "网络";

  const load = async (k: DockerInfraCleanKind) => {
    setLoading(true);
    try {
      const list = await getDockerInfraCleanCandidates(k);
      setRows(list);
      setSelected(list.map((r) => r.id));
      setScanned(true);
    } catch (err) {
      message.error(reportError(err, `查询未使用${label}失败`));
    } finally {
      setLoading(false);
    }
  };

  // 打开或切换类型：有现成候选就直接用（列表已标「未使用」），没有才扫描
  useEffect(() => {
    if (!open) return;
    const seed = seedRef.current ?? [];
    setRows(seed);
    setSelected(seed.map((r) => r.id));
    setScanned(false);
    if (seed.length === 0) {
      load(kind);
    }
    // seedRef 故意不进依赖：候选只在「打开」这一刻取快照
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, kind]);

  const submit = async () => {
    if (selected.length === 0) {
      message.warning(`请选择要清理的${label}`);
      return;
    }
    setCleaning(true);
    try {
      // 网络 / 卷候选已按引擎聚合：把端点编码进标识，任务才能删到对应引擎。
      const payload = isContainer
        ? selected
        : selected.map((id) => {
            const row = rows.find((item) => item.id === id);
            return row?.endpoint ? `${row.endpoint}::${id}` : id;
          });
      const { task_id } = await cleanDockerInfra(kind, payload);
      message.info("已创建清理任务：在后台执行，可查看实时进度");
      onTaskCreated(task_id, `清理${label} [${selected.length} 个]`);
      onCancel();
    } catch (err) {
      message.error(reportError(err, `创建清理${label}任务失败`));
    } finally {
      setCleaning(false);
    }
  };

  const columns: ColumnsType<DockerInfraCleanItem> = [
    { title: "名称", dataIndex: "name", key: "name", ellipsis: true },
  ];
  if (isContainer) {
    columns.push(
      { title: "镜像", dataIndex: "image", key: "image", ellipsis: true },
      { title: "状态", dataIndex: "status", key: "status", width: 90 },
    );
  } else {
    columns.push(
      { title: "驱动", dataIndex: "driver", key: "driver", width: 100 },
      { title: "范围", dataIndex: "scope", key: "scope", width: 90 },
    );
  }
  if (isVolume) {
    columns.push({
      title: "大小",
      dataIndex: "size_bytes",
      key: "size_bytes",
      width: 100,
      render: (v: number) => formatSize(v),
    });
  }

  return (
    <Modal
      title={`清理${label}`}
      open={open}
      onCancel={() => {
        if (!cleaning) {
          onCancel();
        }
      }}
      onOk={submit}
      okText="确认清理"
      cancelText="取消"
      okButtonProps={{
        danger: true,
        disabled: selected.length === 0,
        loading: cleaning,
      }}
      width={680}
      mask={{ closable: !cleaning }}
    >
      <Alert
        type="info"
        showIcon
        title={
          isContainer
            ? "清理非运行状态的容器（exited / created / dead），运行中与暂停中的容器不会出现也不会被删除"
            : isVolume
              ? "清理未被任何容器引用的数据卷，卷内数据会一并删除"
              : "清理未接入任何容器的自定义网络（bridge/host/none 等内置网络已自动排除）"
        }
        description={
          loading
            ? `正在按引擎最新状态核对未使用${label}…`
            : scanned
              ? `引擎最新核对：共 ${rows.length} 个候选${label}，默认全部勾选，可手动取消`
              : `按${isVolume ? "卷" : "资源"}列表当前状态：共 ${rows.length} 个未使用${label}，默认全部勾选；点「重新扫描」可按引擎最新状态再核对一次`
        }
        action={
          <Button
            size="small"
            loading={loading}
            disabled={cleaning}
            onClick={() => load(kind)}
          >
            {scanned ? "再扫一次" : "重新扫描"}
          </Button>
        }
      />
      <Table
        rowKey="id"
        size="small"
        style={{ marginTop: 12 }}
        loading={loading}
        columns={columns}
        dataSource={rows}
        rowSelection={{
          selectedRowKeys: selected,
          onChange: (keys) => setSelected(keys as string[]),
        }}
        pagination={{ pageSize: 8, showTotal: (t) => `共 ${t} 条` }}
        scroll={{ y: 320 }}
        locale={{
          emptyText: loading
            ? "正在核对…"
            : `没有可清理的${label}（列表里的${label}都在使用中）`,
        }}
      />
    </Modal>
  );
}
