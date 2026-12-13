/** Docker 网络表格列定义（名称点开详情；内置网络禁用改配置与删除） */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DockerNetworkItem } from "@/types/container/response";
import { usageNumber } from "./detailShared";
import { ownerLabel } from "./containerColumnsShared";

/** 内置网络提示：bridge/host/none 属系统占用，改配置与删除都会被引擎拒绝 */
const BUILTIN_TIP = "Docker 内置网络不可修改或删除";

/** 子网列：空表示由 Docker 自动分配网段 */
function subnetCell(subnets?: string[]) {
  if (!subnets || subnets.length === 0) {
    return <Tag>自动分配</Tag>;
  }
  return (
    <Space size={4} wrap>
      {subnets.map((s) => (
        <Tag key={s} className="pm-mono">
          {s}
        </Tag>
      ))}
    </Space>
  );
}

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
      width: 220,
      render: (v: string, r) => (
        <Space size={4}>
          <Tooltip title="点击查看网络详情">
            <Button type="link" size="small" onClick={() => opts.onView(r)}>
              {v}
            </Button>
          </Tooltip>
          {r.builtin ? <Tag>内置</Tag> : null}
        </Space>
      ),
    },
    {
      title: "归属",
      key: "engine",
      width: 150,
      render: (_, r) => (
        <Tooltip title={r.endpoint}>
          <Tag>{ownerLabel(r.engine, r.owner)}</Tag>
        </Tooltip>
      ),
    },
    { title: "驱动", dataIndex: "driver", key: "driver", width: 90 },
    { title: "作用域", dataIndex: "scope", key: "scope", width: 90 },
    {
      title: "子网",
      dataIndex: "subnets",
      key: "subnets",
      render: (v: string[] | undefined) => subnetCell(v),
    },
    {
      title: "协议",
      key: "protocols",
      width: 170,
      render: (_, r) => (
        <Space size={4} wrap>
          {r.ipv4 ? <Tag color="blue">IPv4</Tag> : null}
          {r.ipv6 ? <Tag color="purple">IPv6</Tag> : null}
          {r.internal ? <Tag color="orange">内部</Tag> : null}
          {r.attachable ? <Tag color="cyan">可接入</Tag> : null}
        </Space>
      ),
    },
    {
      title: "容器",
      dataIndex: "container_count",
      key: "container_count",
      width: 90,
      render: (v: number) => usageNumber(v),
    },
    {
      title: "操作",
      key: "action",
      width: 220,
      render: (_, r) => (
        <Space size={0}>
          {r.builtin ? (
            <Tooltip title={BUILTIN_TIP}>
              <Button type="link" size="small" disabled>
                配置
              </Button>
            </Tooltip>
          ) : (
            <Button type="link" size="small" onClick={() => opts.onEdit(r)}>
              配置
            </Button>
          )}
          <Button type="link" size="small" onClick={() => opts.onConnect(r)}>
            接入容器
          </Button>
          {r.builtin ? (
            <Tooltip title={BUILTIN_TIP}>
              <Button type="link" size="small" danger disabled>
                删除
              </Button>
            </Tooltip>
          ) : (
            <Popconfirm
              title={`删除网络 ${r.name}？`}
              description="被容器占用的网络无法删除，需先断开全部容器"
              okText="删除"
              cancelText="取消"
              okButtonProps={{ danger: true }}
              onConfirm={() => opts.onRemove(r)}
            >
              <Button type="link" size="small" danger>
                删除
              </Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];
}
