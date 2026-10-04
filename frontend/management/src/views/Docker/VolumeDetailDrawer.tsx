/** 卷详情抽屉：标识 / 用量 / 驱动选项 / 底层状态 */
import { Descriptions, Drawer, Typography } from "antd";
import type { DockerVolumeDetail } from "@/types/docker/detail";
import {
  StringList,
  detailTime,
  formatBytes,
  usageNumber,
} from "./detailShared";

const { Text } = Typography;

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: DockerVolumeDetail | null; /** 卷详情数据（必填，null 表示未加载） */
  loading: boolean; /** 详情加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function VolumeDetailDrawer({
  open,
  detail,
  loading,
  onClose,
}: Props) {
  return (
    <Drawer
      title={detail ? `卷详情 ${detail.name}` : "卷详情"}
      open={open}
      width={720}
      onClose={onClose}
      loading={loading}
    >
      {detail && (
        <>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="名称" span={2}>
              <Text copyable>{detail.name}</Text>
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
