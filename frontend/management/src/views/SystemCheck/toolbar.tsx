/** 体检明细筛选栏：按级别 / 类别过滤，默认只看问题项 */

import { Checkbox, Segmented, Space, Typography } from "antd";
import type {
  SystemCheckCategory,
  SystemCheckLevel,
} from "@/types/system/response";

export type LevelFilter = SystemCheckLevel | "all";
export type CategoryFilter = SystemCheckCategory | "all";

interface CheckToolbarProps {
  level: LevelFilter;
  category: CategoryFilter;
  hideOK: boolean;
  onLevelChange: (value: LevelFilter) => void;
  onCategoryChange: (value: CategoryFilter) => void;
  onHideOKChange: (value: boolean) => void;
}

const levelOptions: { label: string; value: LevelFilter }[] = [
  { label: "全部级别", value: "all" },
  { label: "必须处理", value: "error" },
  { label: "建议处理", value: "warning" },
  { label: "提示", value: "info" },
  { label: "正常", value: "ok" },
];

const categoryOptions: { label: string; value: CategoryFilter }[] = [
  { label: "全部类别", value: "all" },
  { label: "挂载持久化", value: "fstab" },
  { label: "防火墙", value: "firewall" },
  { label: "ESP / 引导", value: "boot" },
  { label: "磁盘容量", value: "disk" },
  { label: "日志", value: "log" },
  { label: "容器", value: "docker" },
  { label: "inode", value: "inode" },
  { label: "系统", value: "system" },
];

export default function CheckToolbar({
  level,
  category,
  hideOK,
  onLevelChange,
  onCategoryChange,
  onHideOKChange,
}: CheckToolbarProps) {
  return (
    <Space wrap size="middle" className="check-toolbar">
      <Typography.Text type="secondary">级别</Typography.Text>
      <Segmented
        size="small"
        options={levelOptions}
        value={level}
        onChange={(v) => onLevelChange(v as LevelFilter)}
        disabled={hideOK}
      />
      <Typography.Text type="secondary">类别</Typography.Text>
      <Segmented
        size="small"
        options={categoryOptions}
        value={category}
        onChange={(v) => onCategoryChange(v as CategoryFilter)}
      />
      <Checkbox
        checked={hideOK}
        onChange={(e) => onHideOKChange(e.target.checked)}
      >
        隐藏正常项
      </Checkbox>
    </Space>
  );
}
