/** Docker 网络 / 卷表格列定义（自 InfraTab.tsx 拆分） */
import { Button, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerNetworkItem,
  DockerVolumeItem,
} from "@/types/docker/response";

/** Docker 网络表格列（点击名称查看网络详情，ISSUE #11） */
export function NetworkColumns(opts: {
  onView: (r: DockerNetworkItem) => void;
}): ColumnsType<DockerNetworkItem> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      render: (v: string, r) => (
        <Tooltip title="点击查看网络详情">
          <Button type="link" size="small" onClick={() => opts.onView(r)}>
            {v}
          </Button>
        </Tooltip>
      ),
    },
    { title: "驱动", dataIndex: "driver", key: "driver" },
    { title: "范围", dataIndex: "scope", key: "scope" },
  ];
}

/** Docker 卷表格列（点击名称查看卷详情，ISSUE #11） */
export function VolumeColumns(opts: {
  onView: (r: DockerVolumeItem) => void;
}): ColumnsType<DockerVolumeItem> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      render: (v: string, r) => (
        <Tooltip title="点击查看卷详情">
          <Button type="link" size="small" onClick={() => opts.onView(r)}>
            {v}
          </Button>
        </Tooltip>
      ),
    },
    { title: "驱动", dataIndex: "driver", key: "driver" },
    {
      title: "挂载点",
      dataIndex: "mountpoint",
      key: "mountpoint",
      ellipsis: true,
    },
  ];
}
