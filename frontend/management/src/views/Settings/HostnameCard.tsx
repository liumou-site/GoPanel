/** 系统设置 — 主机名卡片：静态名 / 内核名展示与修改 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Input,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, SaveOutlined } from "@ant-design/icons";
import type { SystemHostnameInfo } from "@/types/manager/settings/system";

interface Props {
  hostname: SystemHostnameInfo | null;
  loading: boolean;
  acting: boolean;
  onRefresh: () => void;
  /** 保存主机名（由父组件统一处理请求与刷新） */
  onSave: (name: string) => void;
}

export default function HostnameCard({
  hostname,
  loading,
  acting,
  onRefresh,
  onSave,
}: Props) {
  const [input, setInput] = useState("");
  const displayValue = (value?: string) => value || (loading ? "加载中…" : "-");

  useEffect(() => {
    setInput((prev) => prev || hostname?.static || "");
  }, [hostname]);

  const save = () => {
    const name = input.trim();
    if (!name) {
      message.warning("请输入主机名");
      return;
    }
    onSave(name);
  };

  return (
    <Card
      size="small"
      title="主机名"
      extra={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          onClick={onRefresh}
          loading={loading}
        >
          刷新
        </Button>
      }
    >
      <Descriptions size="small" column={2} bordered>
        <Descriptions.Item label="静态主机名">
          <Typography.Text className="ssh-mono" copyable>
            {displayValue(hostname?.static)}
          </Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label="内核当前名">
          <Typography.Text className="ssh-mono" copyable>
            {displayValue(hostname?.transient)}
          </Typography.Text>
          {hostname && !hostname.applied && (
            <Tag style={{ marginLeft: 6 }}>与静态名不一致</Tag>
          )}
        </Descriptions.Item>
      </Descriptions>
      <Space.Compact style={{ marginTop: 12, width: "100%" }}>
        <Input
          placeholder="新主机名（如 server-01 或 panel.example.com）"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onPressEnter={save}
          allowClear
        />
        <Button
          type="primary"
          icon={<SaveOutlined />}
          loading={acting}
          onClick={save}
        >
          保存
        </Button>
      </Space.Compact>
      {hostname?.warnings.map((item) => (
        <Alert
          key={item}
          type="info"
          showIcon
          style={{ marginTop: 8 }}
          title={item}
        />
      ))}
    </Card>
  );
}
