/** 卷详情抽屉：标识 / 用量 / 正在使用该卷的容器 / 驱动选项 / 底层状态 */
import { Button, Descriptions, Drawer, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerVolumeContainer,
  DockerVolumeDetail,
} from "@/types/container/detail";
import {
  DetailTable,
  StringList,
  detailTime,
  formatBytes,
  stateColor,
  usageNumber,
} from "./detailShared";

const { Text } = Typography;

/** 使用该卷的容器表格列（传入 onOpen 时容器名可点开容器详情） */
function containerColumns(
  onOpen?: (id: string) => void,
): ColumnsType<DockerVolumeContainer> {
  return [
    {
      title: "容器名",
      dataIndex: "name",
      render: (v: string, r) => {
        const label = v || r.id.slice(0, 12);
        if (!onOpen) return label;
        return (
          <Button type="link" size="small" onClick={() => onOpen(r.id)}>
            {label}
          </Button>
        );
      },
    },
    {
      title: "状态",
      dataIndex: "state",
      width: 100,
      render: (v: string) => <Tag color={stateColor(v)}>{v || "-"}</Tag>,
    },
    {
      title: "容器内路径",
      dataIndex: "destination",
      ellipsis: true,
      render: (v: string) => (v ? <Text code>{v}</Text> : "-"),
    },
    {
      title: "挂载权限",
      dataIndex: "read_only",
      width: 90,
      render: (v: boolean) => <Tag>{v ? "只读" : "读写"}</Tag>,
    },
  ];
}

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerVolumeDetail | null; /** 卷详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
  onOpenContainer?: (id: string) => void; /** 打开容器详情回调（可选） */
}

export default function VolumeDetailDrawer({
  open,
  detail,
  loading,
  onClose,
  onOpenContainer,
}: Props) {
  return (
    <Drawer
      title={detail ? `卷详情 ${detail.name}` : "卷详情"}
      open={open}
      size={760}
      onClose={onClose}
      loading={loading}
    >
      {detail && (
        <>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="名称" span={2}>
              <Text copyable>{detail.name}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="归属引擎" span={2}>
              {detail.engine || "docker"}
              {detail.endpoint ? ` · ${detail.endpoint}` : ""}
            </Descriptions.Item>
            <Descriptions.Item label="驱动">
              {detail.driver || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="作用域">
              {detail.scope || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="宿主挂载点" span={2}>
              <Text copyable>{detail.mountpoint || "-"}</Text>
            </Descriptions.Item>
            <Descriptions.Item label="创建时间">
              {detailTime(detail.created_at)}
            </Descriptions.Item>
            <Descriptions.Item label="占用空间">
              {usageNumber(detail.size, formatBytes)}
            </Descriptions.Item>
            <Descriptions.Item label="引用容器数" span={2}>
              {usageNumber(detail.ref_count)}
            </Descriptions.Item>
          </Descriptions>

          <DetailTable
            title="正在使用该卷的容器"
            rows={detail.containers ?? []}
            columns={containerColumns(onOpenContainer)}
            rowKey={(r) => r.id}
            empty="无容器使用该卷"
          />
          <StringList
            title="驱动选项"
            items={detail.options}
            empty="无驱动选项"
          />
          <StringList
            title="底层状态"
            items={detail.status}
            empty="驱动未回报状态"
          />
          <StringList title="标签" items={detail.labels} empty="无标签" />
        </>
      )}
    </Drawer>
  );
}
