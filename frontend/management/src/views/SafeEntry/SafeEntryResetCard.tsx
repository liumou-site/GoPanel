/** 安全入口路径重置卡片：随机重置 / 自定义路径 */

import { useState } from "react";
import { Button, Card, Input, Popconfirm, Space } from "antd";
import { ReloadOutlined } from "@ant-design/icons";

interface SafeEntryResetCardProps {
  resetting: boolean; /** 重置操作进行中状态（必填） */
  onReset: (
    custom?: string,
  ) => Promise<boolean>; /** 重置路径回调（必填，传入自定义路径或随机重置） */
}

export default function SafeEntryResetCard({
  resetting,
  onReset,
}: SafeEntryResetCardProps) {
  const [customPath, setCustomPath] = useState("");

  const apply = async (custom?: string) => {
    const ok = await onReset(custom);
    if (ok) setCustomPath("");
  };

  return (
    <Card title="重置路径">
      <Space wrap>
        <Popconfirm
          title="重置后旧地址立即失效，确定继续吗？"
          onConfirm={() => apply()}
        >
          <Button
            type="primary"
            danger
            icon={<ReloadOutlined />}
            loading={resetting}
          >
            随机重置
          </Button>
        </Popconfirm>
        <Input
          placeholder="自定义路径：小写字母与数字，6-32 位"
          style={{ width: 320 }}
          value={customPath}
          onChange={(e) => setCustomPath(e.target.value)}
          onPressEnter={() => apply(customPath.trim())}
        />
        <Button
          loading={resetting}
          disabled={!customPath.trim()}
          onClick={() => apply(customPath.trim())}
        >
          应用自定义路径
        </Button>
      </Space>
    </Card>
  );
}
