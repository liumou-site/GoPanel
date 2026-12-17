/** Docker 构建器表格列定义与行内操作 */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DockerBuilder } from "@/types/container/builder";
import { BuilderStatusTag } from "./builderMeta";
import { detailTime } from "./detailShared";
import { formatBytes } from "@/utils/format";

interface BuilderColumnOptions {
  onView: (r: DockerBuilder) => void;
  onUse: (r: DockerBuilder) => void;
  onBootstrap: (r: DockerBuilder) => void;
  onStop: (r: DockerBuilder) => void;
  onPrune: (r: DockerBuilder) => void;
  onRemove: (r: DockerBuilder) => void;
}

function lifecycleButton(
  r: DockerBuilder,
  opts: BuilderColumnOptions,
): React.ReactNode {
  if (r.driver === "docker") return null;
  if (r.status === "running") {
    return (
      <Button type="link" size="small" onClick={() => opts.onStop(r)}>
        停止
      </Button>
    );
  }
  return (
    <Button type="link" size="small" onClick={() => opts.onBootstrap(r)}>
      启动
    </Button>
  );
}

export function BuilderColumns(
  opts: BuilderColumnOptions,
): ColumnsType<DockerBuilder> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      width: 220,
      render: (v: string, r: DockerBuilder) => (
        <Space size={4}>
          <Tooltip title="点击查看构建器详情">
            <Button type="link" size="small" onClick={() => opts.onView(r)}>
              {v}
            </Button>
          </Tooltip>
          {r.current ? <Tag color="green">当前</Tag> : null}
        </Space>
      ),
    },
    { title: "驱动", dataIndex: "driver", key: "driver", width: 150 },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 100,
      render: (v: string) => <BuilderStatusTag status={v} />,
    },
    {
      title: "节点数",
      dataIndex: "node_count",
      key: "node_count",
      width: 80,
    },
    {
      title: "缓存大小",
      dataIndex: "cache_bytes",
      key: "cache_bytes",
      width: 120,
      render: (v?: number) => (v === undefined ? "-" : formatBytes(v)),
    },
    {
      title: "最近活动",
      dataIndex: "last_activity",
      key: "last_activity",
      width: 170,
      render: (v?: string) => detailTime(v),
    },
    {
      title: "操作",
      key: "action",
      width: 340,
      render: (_: unknown, r: DockerBuilder) => (
        <Space size={0} wrap>
          {!r.current && (r.driver !== "docker" || r.name === "default") ? (
            <Button type="link" size="small" onClick={() => opts.onUse(r)}>
              设为当前
            </Button>
          ) : null}
          {lifecycleButton(r, opts)}
          <Popconfirm
            title={`清理构建器 ${r.name} 的构建缓存？`}
            description="仅清理未被使用的 BuildKit 构建缓存，不影响镜像与容器"
            okText="清理"
            cancelText="取消"
            onConfirm={() => opts.onPrune(r)}
          >
            <Button type="link" size="small">
              清理缓存
            </Button>
          </Popconfirm>
          <Popconfirm
            title={`删除构建器 ${r.name}？`}
            description="将移除该构建器实例及其配置，无法恢复"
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
