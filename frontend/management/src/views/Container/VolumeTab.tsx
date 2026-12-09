/** Docker 卷标签页：列表 + 详情抽屉（含使用容器）+ 创建 / 删除 / 未使用卷清理 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Table, message } from "antd";
import {
  getDockerContainerDetail,
  getDockerVolumeDetail,
  getDockerVolumes,
} from "@/api/container";
import { removeDockerVolume } from "@/api/container_volume";
import type {
  DockerContainerDetail,
  DockerVolumeDetail,
} from "@/types/container/detail";
import type { DockerVolumeItem } from "@/types/container/response";
import type { DockerInfraCleanItem } from "@/types/container/response";
import { VolumeColumns } from "./VolumeColumns";
import VolumeToolbar from "./VolumeToolbar";
import VolumeDetailDrawer from "./VolumeDetailDrawer";
import VolumeCreateModal from "./VolumeCreateModal";
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import CleanInfraModal from "./CleanInfraModals";
import TaskProgressModal from "./TaskProgressModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import EngineScopeTip from "./EngineScopeTip";
import "./container.css";

export default function VolumeTab() {
  const [rows, setRows] = useState<DockerVolumeItem[]>([]);
  const [loading, setLoading] = useState(false);
  // 搜索：keyword 是输入框实时值，applied 是点查询 / 回车后生效的值
  const [keyword, setKeyword] = useState("");
  const [applied, setApplied] = useState("");
  const [engine, setEngine] = useState<string>();
  // 受控分页：antd 默认在总数较小时隐藏「每页条数」选择器（ISSUE #262）
  const { resetPage, pagination } = useListPagination("个卷");

  // 卷详情抽屉 + 从「正在使用该卷的容器」点开的容器详情抽屉
  const [detail, setDetail] = useState<DockerVolumeDetail | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [containerDetail, setContainerDetail] =
    useState<DockerContainerDetail | null>(null);
  const [containerOpen, setContainerOpen] = useState(false);
  const [containerLoading, setContainerLoading] = useState(false);

  const [cleanOpen, setCleanOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getDockerVolumes({ engine }));
    } catch (err) {
      message.error(reportError(err, "加载卷列表失败"));
    } finally {
      setLoading(false);
    }
  }, [engine]);

  // 清理候选直接取列表里已标「未使用」的卷：点清理不再重扫引擎（列表本来
  // 就是按容器挂载关系判定的，重扫只会多等一次且可能与列表状态打架）
  const unusedVolumes = useMemo<DockerInfraCleanItem[]>(
    () =>
      rows
        .filter((r) => r.in_use_known !== false && !r.in_use)
        .map((r) => ({
          id: r.name,
          name: r.name,
          driver: r.driver,
          scope: "local",
          created: 0,
          size_bytes: r.size_bytes,
          mountpoint: r.mountpoint,
          engine: r.engine,
          owner: r.owner,
          endpoint: r.endpoint,
        })),
    [rows],
  );

  // 清理任务（后台执行）：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const cleanTask = useBackgroundTask(load);

  useEffect(() => {
    load();
  }, [load]);

  /** 本地过滤：卷名或挂载点命中关键字即可 */
  const visible = useMemo(() => {
    const kw = applied.trim().toLowerCase();
    if (!kw) return rows;
    return rows.filter(
      (r) =>
        r.name.toLowerCase().includes(kw) ||
        r.mountpoint.toLowerCase().includes(kw),
    );
  }, [rows, applied]);

  /** 打开卷详情抽屉（失败时关闭并提示原因） */
  const showDetail = async (r: DockerVolumeItem) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      setDetail(await getDockerVolumeDetail(r.name, r.endpoint));
    } catch (err) {
      message.error(reportError(err, "加载卷详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  /** 打开容器详情抽屉（卷详情里的「正在使用」表点击容器名） */
  const showContainer = async (id: string) => {
    setContainerOpen(true);
    setContainerDetail(null);
    setContainerLoading(true);
    try {
      setContainerDetail(await getDockerContainerDetail(id));
    } catch (err) {
      message.error(reportError(err, "加载容器详情失败"));
      setContainerOpen(false);
    } finally {
      setContainerLoading(false);
    }
  };

  /** 删除卷（使用中的卷由用户显式确认强制删除，数据会一并丢失） */
  const removeVolume = async (r: DockerVolumeItem, force: boolean) => {
    try {
      await removeDockerVolume(r.name, force, r.endpoint);
      message.success(`卷 ${r.name} 已删除`);
      if (detail?.name === r.name && detail?.endpoint === r.endpoint)
        setDetailOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "删除卷失败"));
    }
  };

  return (
    <div>
      <EngineScopeTip />
      <VolumeToolbar
        engine={engine}
        onEngineChange={(v) => {
          setEngine(v);
          resetPage();
        }}
        keyword={keyword}
        onKeywordChange={setKeyword}
        onSearch={() => {
          setApplied(keyword);
          resetPage();
        }}
        onRefresh={load}
        onCreate={() => setCreateOpen(true)}
        onClean={() => setCleanOpen(true)}
      />
      <Table
        rowKey={(r) => `${r.endpoint ?? ""}::${r.name}`}
        columns={VolumeColumns({ onView: showDetail, onRemove: removeVolume })}
        dataSource={visible}
        loading={loading}
        size="small"
        scroll={{ x: 1180 }}
        pagination={pagination(visible.length)}
      />
      <VolumeDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
        onOpenContainer={showContainer}
      />
      <ContainerDetailDrawer
        open={containerOpen}
        detail={containerDetail}
        loading={containerLoading}
        onClose={() => setContainerOpen(false)}
      />
      <CleanInfraModal
        open={cleanOpen}
        kind="volume"
        initialRows={unusedVolumes}
        onCancel={() => setCleanOpen(false)}
        onTaskCreated={cleanTask.open}
      />
      <TaskProgressModal
        taskId={cleanTask.task?.taskId ?? null}
        title={cleanTask.task?.title ?? ""}
        onClose={cleanTask.close}
      />
      <VolumeCreateModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onCreated={load}
      />
    </div>
  );
}
