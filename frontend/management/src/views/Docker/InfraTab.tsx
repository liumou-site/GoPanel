/** Docker 网络与卷标签页：列表 + 点击名称展开详情抽屉 + 未使用资源清理 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import { ClearOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  getDockerNetworkDetail,
  getDockerNetworks,
  getDockerVolumeDetail,
  getDockerVolumes,
} from "@/api/docker";
import {
  disconnectDockerNetwork,
  removeDockerNetwork,
} from "@/api/docker_network";
import type {
  DockerNetworkContainer,
  DockerNetworkDetail,
  DockerVolumeDetail,
} from "@/types/docker/detail";
import type {
  DockerInfraCleanKind as InfraCleanKind,
  DockerNetworkItem,
  DockerVolumeItem,
} from "@/types/docker/response";
import { NetworkColumns, VolumeColumns } from "./InfraColumns";
import NetworkDetailDrawer from "./NetworkDetailDrawer";
import NetworkCreateModal from "./NetworkCreateModal";
import NetworkUpdateModal from "./NetworkUpdateModal";
import NetworkConnectModal from "./NetworkConnectModal";
import VolumeDetailDrawer from "./VolumeDetailDrawer";
import CleanInfraModal from "./CleanInfraModals";
import TaskProgressModal from "./TaskProgressModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import "./docker.css";

export default function InfraTab() {
  const [networks, setNetworks] = useState<DockerNetworkItem[]>([]);
  const [volumes, setVolumes] = useState<DockerVolumeItem[]>([]);
  const [loading, setLoading] = useState(false);
  // 网络 / 卷详情抽屉（ISSUE #11）：点击名称按需 inspect 单个对象
  const [netDetail, setNetDetail] = useState<DockerNetworkDetail | null>(null);
  const [netOpen, setNetOpen] = useState(false);
  const [volDetail, setVolDetail] = useState<DockerVolumeDetail | null>(null);
  const [volOpen, setVolOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  // 清理弹窗（ISSUE #16）：网络 / 卷各自独立，null 表示未打开
  const [cleanKind, setCleanKind] = useState<InfraCleanKind | null>(null);
  // 网络管理（ISSUE #93）：创建弹窗 / 接入容器弹窗（记录目标网络）
  const [createOpen, setCreateOpen] = useState(false);
  const [connectTarget, setConnectTarget] = useState<DockerNetworkItem | null>(
    null,
  );
  // 更新配置弹窗：需要详情（原值来源），故打开前先 inspect 一次
  const [updateTarget, setUpdateTarget] = useState<DockerNetworkDetail | null>(
    null,
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [nets, vols] = await Promise.all([
        getDockerNetworks(),
        getDockerVolumes(),
      ]);
      setNetworks(nets);
      setVolumes(vols);
    } catch (err) {
      message.error(reportError(err, "加载网络与卷失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  // 清理任务（后台执行）：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const cleanTask = useBackgroundTask(load);

  useEffect(() => {
    load();
  }, [load]);

  /** 打开网络详情抽屉（失败时关闭并提示原因） */
  const showNetwork = async (r: DockerNetworkItem) => {
    setNetOpen(true);
    setNetDetail(null);
    setDetailLoading(true);
    try {
      setNetDetail(await getDockerNetworkDetail(r.id));
    } catch (err) {
      message.error(reportError(err, "加载网络详情失败"));
      setNetOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  /** 打开卷详情抽屉（失败时关闭并提示原因） */
  const showVolume = async (r: DockerVolumeItem) => {
    setVolOpen(true);
    setVolDetail(null);
    setDetailLoading(true);
    try {
      setVolDetail(await getDockerVolumeDetail(r.name));
    } catch (err) {
      message.error(reportError(err, "加载卷详情失败"));
      setVolOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  /** 断开容器与网络（按当前网络 ID 定位，断开后重载详情） */
  const disconnectContainer = async (container: DockerNetworkContainer) => {
    if (!netDetail) return;
    try {
      await disconnectDockerNetwork(netDetail.id, container.id, true);
      message.success(`容器 ${container.name || container.id} 已断开`);
      setNetDetail(await getDockerNetworkDetail(netDetail.id));
      load();
    } catch (err) {
      message.error(reportError(err, "断开网络失败"));
    }
  };

  /** 打开更新配置弹窗（先取详情，字段全部按原值预填） */
  const openUpdate = async (r: DockerNetworkItem) => {
    try {
      setUpdateTarget(await getDockerNetworkDetail(r.id));
    } catch (err) {
      message.error(reportError(err, "加载网络详情失败"));
    }
  };

  /** 删除网络（被容器占用时后端会拒绝，弹出原因） */
  const removeNetwork = async (r: DockerNetworkItem) => {
    try {
      await removeDockerNetwork(r.id);
      message.success(`网络 ${r.name} 已删除`);
      load();
    } catch (err) {
      message.error(reportError(err, "删除网络失败"));
    }
  };

  return (
    <div>
      <Space className="docker-filter-bar">
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreateOpen(true)}
        >
          创建网络
        </Button>
        <Button
          danger
          icon={<ClearOutlined />}
          onClick={() => setCleanKind("network")}
        >
          清理网络
        </Button>
        <Button
          danger
          icon={<ClearOutlined />}
          onClick={() => setCleanKind("volume")}
        >
          清理卷
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
      </Space>
      <div className="docker-infra-row">
        <Card title="网络" className="docker-infra-card" size="small">
          <Table
            rowKey="id"
            columns={NetworkColumns({
              onView: showNetwork,
              onEdit: openUpdate,
              onConnect: setConnectTarget,
              onRemove: removeNetwork,
            })}
            dataSource={networks}
            loading={loading}
            size="small"
          />
        </Card>
        <Card title="卷" className="docker-infra-card" size="small">
          <Table
            rowKey="name"
            columns={VolumeColumns({ onView: showVolume })}
            dataSource={volumes}
            loading={loading}
            size="small"
          />
        </Card>
      </div>
      <NetworkDetailDrawer
        open={netOpen}
        detail={netDetail}
        loading={detailLoading}
        onClose={() => setNetOpen(false)}
        onDisconnect={disconnectContainer}
        onEdit={(d) => {
          setNetOpen(false);
          setUpdateTarget(d);
        }}
      />
      <VolumeDetailDrawer
        open={volOpen}
        detail={volDetail}
        loading={detailLoading}
        onClose={() => setVolOpen(false)}
      />
      <CleanInfraModal
        open={cleanKind !== null}
        kind={cleanKind ?? "network"}
        onCancel={() => setCleanKind(null)}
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
        onCancel={() => setConnectTarget(null)}
        onDone={() => {
          // 连接后容器列表变化：抽屉开着时按当前网络 ID 重载详情
          if (netOpen && netDetail) {
            getDockerNetworkDetail(netDetail.id)
              .then(setNetDetail)
              .catch((err) =>
                message.error(reportError(err, "刷新网络详情失败")),
              );
          }
        }}
      />
    </div>
  );
}
