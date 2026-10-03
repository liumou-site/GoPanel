/**
 * 安装向导第 1 步的「特殊权限」确认：应用声明了 [permissions]（host 网络 /
 * 特权容器 / 容器能力 / 宿主机系统文件挂载）时展示风险提示，用户勾选确认后
 * 才允许继续安装（后端同样强制校验）。
 */
import { Alert, Checkbox, Typography } from "antd";
import type { StoreAppPermissions } from "@/types/store/response";

interface InstallPermissionNoticeProps {
  permissions: StoreAppPermissions;
  confirmed: boolean;
  onConfirmedChange: (confirmed: boolean) => void;
}

export default function InstallPermissionNotice({
  permissions,
  confirmed,
  onConfirmedChange,
}: InstallPermissionNoticeProps) {
  // 列表字段按可选处理（旧后端可能返回 null），避免渲染期读取 null.length
  const capAdd = permissions.cap_add || [];
  const systemFiles = permissions.system_files || [];
  return (
    <>
      <div className="store-form-group">特殊权限</div>
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 12 }}
        message="该应用声明了以下特殊权限，请在了解风险后确认"
        description={
          <div
            style={{
              display: "flex",
              flexDirection: "column",
              gap: 4,
              fontSize: 12,
            }}
          >
            {permissions.host_network ? (
              <span>
                • host 网络模式：容器与宿主机共享网络栈，端口直接监听宿主机，
                无端口映射隔离；
              </span>
            ) : null}
            {permissions.privileged ? (
              <span>• 特权容器：容器可访问宿主机全部设备与内核能力；</span>
            ) : null}
            {capAdd.length > 0 ? (
              <span>• 附加内核能力：{capAdd.join("、")}；</span>
            ) : null}
            {systemFiles.length > 0 ? (
              <span>
                • 只读挂载宿主机系统文件：
                {systemFiles.join("、")}；
              </span>
            ) : null}
            {permissions.description ? (
              <Typography.Text type="secondary">
                {permissions.description}
              </Typography.Text>
            ) : null}
          </div>
        }
      />
      <Checkbox
        style={{ marginBottom: 12 }}
        checked={confirmed}
        onChange={(e) => onConfirmedChange(e.target.checked)}
      >
        <span style={{ fontSize: 12 }}>
          我已阅读并同意该应用的特殊权限要求，风险由本人承担
        </span>
      </Checkbox>
    </>
  );
}
