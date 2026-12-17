/** LXC 默认容器磁盘保存路径卡片：展示当前默认存储根目录。 */
import { Card, Space, Typography } from "antd";
import type { LXCStorageSettings } from "@/types/container/lxc_image";

export default function LXCStorageCard({
  settings,
}: {
  settings: LXCStorageSettings | null;
}) {
  return (
    <Card size="small" title="容器存储" style={{ marginBottom: 16 }}>
      <Space wrap>
        <span className="text-secondary">当前默认容器磁盘保存路径</span>
        <Typography.Text copyable code>
          {settings?.dir || "加载中..."}
        </Typography.Text>
      </Space>
      <div className="text-secondary" style={{ marginTop: 8 }}>
        新创建容器默认保存到 &lt;保存路径&gt;/&lt;容器
        ID&gt;/；创建容器时可在「宿主机存储目录」中修改为数据盘目录，避免占用宿主机系统盘。
      </div>
    </Card>
  );
}
