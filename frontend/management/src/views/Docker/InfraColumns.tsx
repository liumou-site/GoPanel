/** Docker 网络 / 卷表格列定义（自 InfraTab.tsx 拆分） */
import { Button, Popconfirm, Space, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerNetworkItem,
  DockerVolumeItem,
} from "@/types/docker/response";

/** Docker 网络表格列（点击名称查看详情，行内提供配置 / 接入 / 删除） */
export function NetworkColumns(opts: {
  onView: (r: DockerNetworkItem) => void;
  onEdit: (r: DockerNetworkItem) => void;
  onConnect: (r: DockerNetworkItem) => void;
  onRemove: (r: DockerNetworkItem) => void;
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
    {
      title: "操作",
      key: "action",
      width: 190,
      render: (_, r) => (
        <Space size={0}>
          <Button type="link" size="small" onClick={() => opts.onEdit(r)}>
            配置
          </Button>
          <Button type="link" size="small" onClick={() => opts.onConnect(r)}>
            接入容器
          </Button>
          <Popconfirm
            title={`删除网络 ${r.name}？`}
            description="被容器占用的网络无法删除"
            okText="删除"
            cancelText="取消"
            okButtonProps={{ danger: true }}
            onConfirm={() => opts.onRemove(r)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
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
