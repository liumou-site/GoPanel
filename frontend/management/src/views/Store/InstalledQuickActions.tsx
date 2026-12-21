/** 已安装应用卡片标签行快捷入口：参数 / 备份。
 *  日志与导出离线安装包属于底部操作区的应用动作，统一放在 InstalledActions。 */
import { Button, Tooltip } from "antd";
import { CloudUploadOutlined, SettingOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { StoreInstalledItem } from "@/types/store/response";

interface InstalledQuickActionsProps {
  item: StoreInstalledItem; /** 已安装应用数据（必填） */
  installing: boolean; /** 安装任务进行中（禁用备份） */
  onParams: (item: StoreInstalledItem) => void; // 安装参数回调（必填）
}

export default function InstalledQuickActions({
  item,
  installing,
  onParams,
}: InstalledQuickActionsProps) {
  const navigate = useNavigate();
  return (
    <>
      <Tooltip title="查看安装参数（变量 / KEY=VALUE）">
        <Button
          type="text"
          size="small"
          icon={<SettingOutlined />}
          aria-label="参数"
          onClick={() => onParams(item)}
        />
      </Tooltip>
      <Tooltip title="备份与恢复（备份中心，按该应用筛选）">
        <Button
          type="text"
          size="small"
          icon={<CloudUploadOutlined />}
          aria-label="备份"
          disabled={installing}
          onClick={() =>
            navigate(
              `/manager/backup?tab=records&target_type=app&target_id=${item.id}&keyword=${encodeURIComponent(item.ident)}`,
            )
          }
        />
      </Tooltip>
    </>
  );
}
