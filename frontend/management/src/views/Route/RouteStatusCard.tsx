/** 路由管理状态卡：环境 / 权限 / 内核开关 / 默认出口 */
import { Card, Descriptions, Tag, Typography } from "antd";
import type { RouteStatus } from "@/types/route/response";

interface Props {
  status: RouteStatus | null; /** 路由管理状态 */
  loading: boolean; /** 加载中 */
}

/** 反向路径过滤模式的中文说明 */
const RPF_LABEL: Record<string, string> = {
  off: "已关闭",
  strict: "严格（1）",
  loose: "宽松（2）",
};

/** 默认出口网卡（status.devices 中标记 default 的那个） */
function defaultDevice(status: RouteStatus | null): string {
  const device = (status?.devices || []).find((d) => d.default);
  return device ? device.name : "未识别";
}

export default function RouteStatusCard({ status, loading }: Props) {
  const permission = status?.permission;
  return (
    <Card size="small" loading={loading} className="rt-status-card">
      <Descriptions size="small" column={{ xs: 1, sm: 2, lg: 4 }}>
        <Descriptions.Item label="iproute2">
          {status?.available ? (
            <Tag color="green">可用</Tag>
          ) : (
            <Tag color="red">未检测到</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="读写权限">
          {permission?.can_write ? (
            <Tag color="green">可读写</Tag>
          ) : (
            <Tag color="orange">只读</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="内核转发">
          {status?.ip_forward ? (
            <Tag color="green">已开启</Tag>
          ) : (
            <Tag>未开启</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="反向路径过滤">
          {status?.rp_filter
            ? RPF_LABEL[status.rp_filter] || status.rp_filter
            : "未知"}
        </Descriptions.Item>
        <Descriptions.Item label="默认出口">
          {defaultDevice(status)}
        </Descriptions.Item>
        <Descriptions.Item label="网卡数">
          {(status?.devices || []).length}
        </Descriptions.Item>
      </Descriptions>
      {status?.message && (
        <Typography.Text type="secondary">{status.message}</Typography.Text>
      )}
    </Card>
  );
}
