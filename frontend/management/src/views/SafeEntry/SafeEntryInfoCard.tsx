/** 安全入口状态卡片：启停开关 + 路径 / 登录地址 / 更新信息 */

import {
  Button,
  Card,
  Descriptions,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import { CopyOutlined } from "@ant-design/icons";
import type { SafeEntryInfo } from "@/types/manager/network/response";
import { formatDateTime } from "@/utils/format";

interface SafeEntryInfoCardProps {
  info: SafeEntryInfo | null; /** 安全入口信息（必填） */
  loading: boolean; /** 加载中状态（必填） */
  toggling: boolean; /** 启停切换操作中状态（必填） */
  loginPath: string; /** 当前登录路径（必填） */
  onToggle: (enabled: boolean) => void; /** 启停切换回调（必填） */
  onCopy: (loginUrl?: string) => void; /** 复制登录地址回调（必填） */
}

export default function SafeEntryInfoCard({
  info,
  loading,
  toggling,
  loginPath,
  onToggle,
  onCopy,
}: SafeEntryInfoCardProps) {
  const loginURL = info?.loginUrl
    ? `${window.location.origin}#${info.loginUrl}`
    : "";

  return (
    <Card loading={loading} style={{ marginBottom: 16 }}>
      <Descriptions column={1} bordered size="small">
        <Descriptions.Item label="状态">
          <Space>
            <Tag color={info?.enabled ? "green" : "default"}>
              {info?.enabled ? "已启用" : "未启用"}
            </Tag>
            <Switch
              checked={!!info?.enabled}
              loading={toggling}
              onChange={onToggle}
            />
          </Space>
        </Descriptions.Item>
        <Descriptions.Item label="随机路径">
          {info?.path ? (
            <Typography.Text code>{info.path}</Typography.Text>
          ) : (
            "—"
          )}
        </Descriptions.Item>
        <Descriptions.Item label="登录地址">
          {loginURL ? (
            <Space>
              <Typography.Text copyable={false}>{loginURL}</Typography.Text>
              <Button
                size="small"
                icon={<CopyOutlined />}
                onClick={() => onCopy(info?.loginUrl)}
              >
                复制
              </Button>
            </Space>
          ) : (
            "—"
          )}
        </Descriptions.Item>
        <Descriptions.Item label="当前会话地址">
          <Typography.Text code># {loginPath}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="最近更新">
          {info?.updatedAt ? formatDateTime(info.updatedAt * 1000) : "—"}
        </Descriptions.Item>
      </Descriptions>
    </Card>
  );
}
