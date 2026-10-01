/** Docker 网络与卷标签页 */
import { useEffect, useState } from "react";
import { Card, Table } from "antd";
import type { ColumnsType } from "antd/es/table";
import { getDockerNetworks, getDockerVolumes } from "@/api/docker";
import type {
  DockerNetworkItem,
  DockerVolumeItem,
} from "@/types/docker/response";
import "./docker.css";

export default function InfraTab() {
  const [networks, setNetworks] = useState<DockerNetworkItem[]>([]);
  const [volumes, setVolumes] = useState<DockerVolumeItem[]>([]);

  useEffect(() => {
    getDockerNetworks()
      .then(setNetworks)
      .catch(() => setNetworks([]));
    getDockerVolumes()
      .then(setVolumes)
      .catch(() => setVolumes([]));
  }, []);

  const netCols: ColumnsType<DockerNetworkItem> = [
    { title: "名称", dataIndex: "name", key: "name" },
    { title: "驱动", dataIndex: "driver", key: "driver" },
    { title: "范围", dataIndex: "scope", key: "scope" },
  ];
  const volCols: ColumnsType<DockerVolumeItem> = [
    { title: "名称", dataIndex: "name", key: "name" },
    { title: "驱动", dataIndex: "driver", key: "driver" },
    {
      title: "挂载点",
      dataIndex: "mountpoint",
      key: "mountpoint",
      ellipsis: true,
    },
  ];

  return (
    <div className="docker-infra-row">
      <Card title="网络" className="docker-infra-card" size="small">
        <Table
          rowKey="id"
          columns={netCols}
          dataSource={networks}
          size="small"
        />
      </Card>
      <Card title="卷" className="docker-infra-card" size="small">
        <Table
          rowKey="name"
          columns={volCols}
          dataSource={volumes}
          size="small"
        />
      </Card>
    </div>
  );
}
