/** Docker 卷表格列定义（名称点开详情；使用中的卷需显式确认强制删除） */
import { Button, Popconfirm, Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DockerVolumeItem } from "@/types/container/response";
import { detailTime, formatBytes, usageNumber } from "./detailShared";
import { ownerLabel } from "./containerColumnsShared";

const { Text } = Typography;

/** 删除确认：使用中的卷给出数据丢失与容器挂载失效的明确提示 */
function removeButton(
  r: DockerVolumeItem,
  onRemove: (r: DockerVolumeItem, force: boolean) => void,
) {
  // 使用状态未知（容器挂载与 system df 都没取到）时按「可能在用」处理：
  // 走强制删除的二次确认，避免把在用卷当未使用直接删掉
  if (!r.in_use && r.in_use_known !== false) {
    return (
      <Popconfirm
        title={`删除卷 ${r.name}？`}
        description="卷内数据会一并删除，无法恢复"
        okText="删除"
        cancelText="取消"
        okButtonProps={{ danger: true }}
        onConfirm={() => onRemove(r, false)}
      >
        <Button type="link" size="small" danger>
          删除
        </Button>
      </Popconfirm>
    );
  }
  return (
    <Popconfirm
      title={`卷 ${r.name} 正在被容器使用`}
      description={
        <span>
          强制删除会丢失卷内数据，且引用它的容器挂载会失效。
          <br />
          建议先停止 / 删除相关容器，再删除该卷。
        </span>
      }
      okText="强制删除"
      cancelText="取消"
      okButtonProps={{ danger: true }}
      onConfirm={() => onRemove(r, true)}
    >
      <Button type="link" size="small" danger>
        删除
      </Button>
    </Popconfirm>
  );
}

/** Docker 卷表格列（点击名称查看卷详情） */
export function VolumeColumns(opts: {
  onView: (r: DockerVolumeItem) => void;
  onRemove: (r: DockerVolumeItem, force: boolean) => void;
}): ColumnsType<DockerVolumeItem> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      width: 240,
      render: (v: string, r) => (
        <Tooltip
          title={
            <span>
              {v}
              <br />
              点击查看卷详情
            </span>
          }
        >
          <Button
            type="link"
            size="small"
            onClick={() => opts.onView(r)}
            style={{
              maxWidth: 210,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
              display: "inline-block",
              verticalAlign: "bottom",
            }}
          >
            {v}
          </Button>
        </Tooltip>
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
    {
      title: "挂载点",
      dataIndex: "mountpoint",
      key: "mountpoint",
      ellipsis: true,
      render: (v: string) => <Text copyable={!!v}>{v || "-"}</Text>,
    },
    {
      title: "占用空间",
      dataIndex: "size_bytes",
      key: "size_bytes",
      width: 110,
      render: (v: number) => usageNumber(v, formatBytes),
    },
    {
      title: "引用容器",
      dataIndex: "ref_count",
      key: "ref_count",
      width: 100,
      render: (v: number) => usageNumber(v),
    },
    {
      title: "状态",
      dataIndex: "in_use",
      key: "in_use",
      width: 100,
      render: (v: boolean, r) => {
        // 后端取不到容器挂载又没拿到 system df 引用数时，不能冒充「未使用」
        if (r.in_use_known === false) {
          return (
            <Tooltip title="容器挂载关系与 system df 都没取到，无法判定；可点刷新重试">
              <Tag>未知</Tag>
            </Tooltip>
          );
        }
        return v ? <Tag color="orange">使用中</Tag> : <Tag>未使用</Tag>;
      },
    },
    {
      title: "创建时间",
      dataIndex: "created_at",
      key: "created_at",
      width: 170,
      render: (v: string) => detailTime(v),
    },
    {
      title: "操作",
      key: "action",
      width: 140,
      render: (_, r) => (
        <Space size={0}>
          <Button type="link" size="small" onClick={() => opts.onView(r)}>
            详情
          </Button>
          {removeButton(r, opts.onRemove)}
        </Space>
      ),
    },
  ];
}
