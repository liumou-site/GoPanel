/** IP 白名单新增栏：IP / CIDR 输入 + 备注 */

import { Button, Card, Input, Space } from "antd";
import { PlusOutlined } from "@ant-design/icons";

interface IpWhitelistToolbarProps {
  ip: string; /** 输入的 IP 或 CIDR 地址（必填） */
  remark: string; /** 备注信息（必填） */
  submitting: boolean; /** 提交中状态（必填） */
  onIpChange: (value: string) => void; /** IP 输入变更回调（必填） */
  onRemarkChange: (value: string) => void; /** 备注输入变更回调（必填） */
  onSubmit: () => void; /** 点击添加按钮回调（必填） */
}

export default function IpWhitelistToolbar({
  ip,
  remark,
  submitting,
  onIpChange,
  onRemarkChange,
  onSubmit,
}: IpWhitelistToolbarProps) {
  return (
    <Card style={{ marginBottom: 16 }}>
      <Space wrap>
        <Input
          placeholder="IP 地址或 CIDR 段，如 192.168.1.10 或 10.0.0.0/8"
          style={{ width: 360 }}
          value={ip}
          onChange={(e) => onIpChange(e.target.value)}
          onPressEnter={onSubmit}
        />
        <Input
          placeholder="备注（可选）"
          style={{ width: 200 }}
          value={remark}
          onChange={(e) => onRemarkChange(e.target.value)}
        />
        <Button
          type="primary"
          icon={<PlusOutlined />}
          loading={submitting}
          onClick={onSubmit}
        >
          添加
        </Button>
      </Space>
    </Card>
  );
}
