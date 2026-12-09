/** Docker 网络标签页：列表 + 详情抽屉 + 创建 / 更新 / 接入 / 断开 + 未使用网络清理 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Table, message } from "antd";
import { getDockerNetworkDetail, getDockerNetworks } from "@/api/container";
import {
  disconnectDockerNetwork,
  removeDockerNetwork,
} from "@/api/container_network";
import type {
  DockerNetworkContainer,
  DockerNetworkDetail,
} from "@/types/container/detail";
import type { DockerNetworkItem } from "@/types/container/response";
import { NetworkColumns } from "./NetworkColumns";
import NetworkToolbar from "./NetworkToolbar";
import NetworkDetailDrawer from "./NetworkDetailDrawer";
import NetworkCreateModal from "./NetworkCreateModal";
import NetworkUpdateModal from "./NetworkUpdateModal";
import NetworkConnectModal from "./NetworkConnectModal";
import CleanInfraModal from "./CleanInfraModals";
import TaskProgressModal from "./TaskProgressModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import { useListPagination } from "./listPagination";
import EngineScopeTip from "./EngineScopeTip";
import "./container.css";

export default function NetworkTab() {
  const [rows, setRows] = useState<DockerNetworkItem[]>([]);
  const [loading, setLoading] = useState(false);
  // 搜索：keyword 是输入框实时值，applied 是点查询 / 回车后生效的值
  const [keyword, setKeyword] = useState("");
  const [applied, setApplied] = useState("");
  const [driver, setDriver] = useState<string>();
  const [engine, setEngine] = useState<string>();
  // 受控分页：antd 默认在总数较小时隐藏「每页条数」选择器（ISSUE #262）
  const { resetPage, pagination } = useListPagination("个网络");

  // 详情抽屉（点击名称按需 inspect 单个对象）
  const [detail, setDetail] = useState<DockerNetworkDetail | null>(null);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);

  const [cleanOpen, setCleanOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  // 接入容器弹窗的目标网络；更新配置需要详情（原值来源），故先 inspect 一次
  const [connectTarget, setConnectTarget] = useState<DockerNetworkItem | null>(
    null,
  );
  const [updateTarget, setUpdateTarget] = useState<DockerNetworkDetail | null>(
    null,
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getDockerNetworks({ engine }));
    } catch (err) {
      message.error(reportError(err, "加载网络列表失败"));
    } finally {
      setLoading(false);
    }
  }, [engine]);

  // 清理任务（后台执行）：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const cleanTask = useBackgroundTask(load);

  useEffect(() => {
    load();
  }, [load]);

  /** 驱动筛选可选项（按当前数据动态生成，避免出现空结果的下拉项） */
  const drivers = useMemo(
    () => Array.from(new Set(rows.map((r) => r.driver).filter(Boolean))),
    [rows],
  );

  /** 本地过滤：网络名或子网命中关键字即可 */
  const visible = useMemo(() => {
    const kw = applied.trim().toLowerCase();
    return rows.filter((r) => {
      if (driver && r.driver !== driver) return false;
      if (!kw) return true;
      if (r.name.toLowerCase().includes(kw)) return true;
      return (r.subnets ?? []).some((s) => s.toLowerCase().includes(kw));
    });
  }, [rows, applied, driver]);

  /** 当前详情是否为内置网络（bridge/host/none 不允许改配置） */
  const detailBuiltin = useMemo(
    () =>
      detail ? Boolean(rows.find((r) => r.id === detail.id)?.builtin) : false,
    [detail, rows],
  );

  /** 打开网络详情抽屉（失败时关闭并提示原因） */
  const showDetail = async (r: DockerNetworkItem) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      setDetail(await getDockerNetworkDetail(r.id, r.endpoint));
    } catch (err) {
      message.error(reportError(err, "加载网络详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  /** 断开容器与网络（按当前网络 ID 定位，断开后重载详情与列表） */
  const disconnectContainer = async (container: DockerNetworkContainer) => {
    if (!detail) return;
    try {
      await disconnectDockerNetwork(
        detail.id,
        container.id,
        true,
        detail.endpoint,
      );
      message.success(`容器 ${container.name || container.id} 已断开`);
      setDetail(await getDockerNetworkDetail(detail.id, detail.endpoint));
      load();
    } catch (err) {
      message.error(reportError(err, "断开网络失败"));
    }
  };

  /** 打开更新配置弹窗（先取详情，字段全部按原值预填） */
  const openUpdate = async (r: DockerNetworkItem) => {
    try {
      setUpdateTarget(await getDockerNetworkDetail(r.id, r.endpoint));
    } catch (err) {
      message.error(reportError(err, "加载网络详情失败"));
    }
  };

  /** 删除网络（被容器占用时后端会拒绝，弹出原因） */
  const removeNetwork = async (r: DockerNetworkItem) => {
    try {
      await removeDockerNetwork(r.id, r.endpoint);
      message.success(`网络 ${r.name} 已删除`);
      load();
    } catch (err) {
      message.error(reportError(err, "删除网络失败"));
    }
  };

  return (
    <div>
      <EngineScopeTip />
      <NetworkToolbar
        engine={engine}
        onEngineChange={(v) => {
          setEngine(v);
          resetPage();
        }}
        keyword={keyword}
        onKeywordChange={setKeyword}
        driver={driver}
        drivers={drivers}
        onDriverChange={(v) => {
          setDriver(v);
          resetPage();
        }}
        onSearch={() => {
          setApplied(keyword);
          resetPage();
        }}
        onRefresh={load}
        onCreate={() => setCreateOpen(true)}
        onClean={() => setCleanOpen(true)}
      />
      <Table
        rowKey={(r) => `${r.endpoint ?? ""}::${r.id}`}
        columns={NetworkColumns({
          onView: showDetail,
          onEdit: openUpdate,
          onConnect: setConnectTarget,
          onRemove: removeNetwork,
        })}
        dataSource={visible}
        loading={loading}
        size="small"
        scroll={{ x: 1180 }}
        pagination={pagination(visible.length)}
      />
      <NetworkDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
        onDisconnect={disconnectContainer}
        onEdit={
          detailBuiltin
            ? undefined
            : (d) => {
                setDetailOpen(false);
                setUpdateTarget(d);
              }
        }
      />
      <CleanInfraModal
        open={cleanOpen}
        kind="network"
        onCancel={() => setCleanOpen(false)}
        onTaskCreated={cleanTask.open}
      />
      <TaskProgressModal
        taskId={cleanTask.task?.taskId ?? null}
        title={cleanTask.task?.title ?? ""}
        onClose={cleanTask.close}
      />
      <NetworkCreateModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onCreated={load}
      />
      <NetworkUpdateModal
        open={updateTarget !== null}
        detail={updateTarget}
        onCancel={() => setUpdateTarget(null)}
        onUpdated={load}
      />
      <NetworkConnectModal
        open={connectTarget !== null}
        networkId={connectTarget?.id ?? ""}
        endpoint={connectTarget?.endpoint}
        onCancel={() => setConnectTarget(null)}
        onDone={() => {
          // 连接后容器列表变化：抽屉开着时按当前网络 ID 重载详情
          if (detailOpen && detail) {
            getDockerNetworkDetail(detail.id, detail.endpoint)
              .then(setDetail)
              .catch((err) =>
                message.error(reportError(err, "刷新网络详情失败")),
              );
          }
        }}
      />
    </div>
  );
}
