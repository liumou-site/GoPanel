/** 容器页 · 绑定组管理页签。 */
import { Alert } from "antd";
import { LXCBindGroupManager } from "./LXCBindGroupManager";

export default function LXCBindGroupsTab() {
  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="绑定组用于在不同 LXC 容器间复用一套宿主机目录挂载配置。"
        description="创建容器时可导入，编辑容器目录绑定时可一键应用；组变更不会自动改写已应用的容器。"
      />
      <LXCBindGroupManager />
    </div>
  );
}
