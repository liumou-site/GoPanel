/**
 * 容器挂载目录映射表
 *
 * 展示容器内路径 → 宿主机源路径的映射（bind / volume），
 * 是容器化部署时定位站点数据在宿主机实际位置的关键信息。
 */

import { Table, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ServiceMount } from "@/types/services/response";

interface ServiceMountsProps {
  /** 挂载列表（必填） */
  mounts: ServiceMount[];
}

/** 挂载类型标签 */
function MountTypeTag({ value }: { value: string }) {
  const color = value === `bind` ? `blue` : `default`;
  return <Tag color={color}>{value}</Tag>;
}

/** 挂载列定义 */
const mountColumns: ColumnsType<ServiceMount> = [
  {
    title: "容器内路径",
    dataIndex: "destination",
    render: (value: string) => <code>{value}</code>,
  },
  {
    title: "宿主机路径",
    dataIndex: "source",
    render: (value: string) => <code>{value}</code>,
  },
  {
    title: "类型",
    dataIndex: "type",
    width: 100,
    render: (value: string) => <MountTypeTag value={value} />,
  },
  {
    title: "权限",
    dataIndex: "rw",
    width: 80,
    render: (rw: boolean) => (rw ? "读写" : "只读"),
  },
];

export default function ServiceMounts({ mounts }: ServiceMountsProps) {
  const list = mounts ?? [];
  if (list.length === 0) {
    return (
      <div style={{ color: "var(--motrix-text-muted)" }}>
        容器未声明挂载卷，配置仅存在于容器内部（将经 Docker API
        读取，无法直接从宿主机获取站点数据）
      </div>
    );
  }
  return (
    <Table<ServiceMount>
      rowKey="destination"
      size="small"
      pagination={false}
      columns={mountColumns}
      dataSource={list}
    />
  );
}
