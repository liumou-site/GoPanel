/** 已安装应用卡片标签行快捷入口：日志 / 参数 / 导出 / 备份（查看类按钮集中此处）。 */
import { Button, Tooltip } from "antd";
import {
  CloudUploadOutlined,
  ExportOutlined,
  FileTextOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import type { StoreInstalledItem } from "@/types/store/response";

interface InstalledQuickActionsProps {
  item: StoreInstalledItem; /** 已安装应用数据（必填） */
  installing: boolean; /** 安装任务进行中（禁用导出 / 备份） */
  onLogs: (item: StoreInstalledItem) => void; // 日志回调（必填）
  onParams: (item: StoreInstalledItem) => void; // 安装参数回调（必填）
  onExport: (item: StoreInstalledItem) => void; // 导出离线安装包回调（必填）
}

export default function InstalledQuickActions({
  item,
  installing,
  onLogs,
  onParams,
  onExport,
}: InstalledQuickActionsProps) {
  const navigate = useNavigate();
  return (
    <>
      <Tooltip title="日志">
        <Button
          type="text"
          size="small"
          icon={<FileTextOutlined />}
          aria-label="日志"
          onClick={() => onLogs(item)}
        />
      </Tooltip>
      <Tooltip title="查看安装参数（变量 / KEY=VALUE）">
        <Button
          type="text"
          size="small"
          icon={<SettingOutlined />}
          aria-label="参数"
          onClick={() => onParams(item)}
        />
      </Tooltip>
      <Tooltip title="导出离线安装包（仅当前主机架构，可导入其他机器离线安装）">
        <Button
          type="text"
          size="small"
          icon={<ExportOutlined />}
          aria-label="导出"
          disabled={installing}
          onClick={() => onExport(item)}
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
