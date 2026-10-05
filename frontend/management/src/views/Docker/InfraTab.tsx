/** Docker 网络与卷标签页：列表 + 点击名称展开详情抽屉 + 未使用资源清理 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Space, Table, message } from "antd";
import { ClearOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  getDockerNetworkDetail,
  getDockerNetworks,
  getDockerVolumeDetail,
  getDockerVolumes,
} from "@/api/docker";
import type {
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
import VolumeDetailDrawer from "./VolumeDetailDrawer";
import CleanInfraModal from "./CleanInfraModals";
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

  return (
    <div>
      <Space className="docker-filter-bar">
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
            columns={NetworkColumns({ onView: showNetwork })}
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
        onDone={load}
      />
    </div>
  );
}
