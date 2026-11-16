/** 堡垒机主机统计条：总数 / 在线 / 离线 / 未检测 */

import { Space, Statistic } from "antd";
import type { BastionStatus } from "@/types/bastion/response";
import { useStatusColors } from "@/hooks/useStatusColors";
import "./bastion.css";

export default function BastionStats({
  status,
}: {
  status: BastionStatus | null;
}) {
  const { successText, errorText } = useStatusColors();
  return (
    <Space className="bastion-stat-card" size={24} wrap>
      <Statistic title="主机总数" value={status?.total ?? 0} />
      <Statistic
        title="在线"
        value={status?.online ?? 0}
        styles={{ content: { color: successText } }}
      />
      <Statistic
        title="离线"
        value={status?.offline ?? 0}
        styles={{ content: { color: errorText } }}
      />
      <Statistic title="未检测" value={status?.unknown ?? 0} />
    </Space>
  );
}
