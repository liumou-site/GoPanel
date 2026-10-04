/** 堡垒机列表工具栏（筛选 + 操作） */
import { Button, Input, Select, Space } from "antd";
import {
  AppstoreOutlined,
  DownloadOutlined,
  ImportOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import type { BastionGroup } from "@/types/bastion/response";
import "./bastion.css";

interface Props {
  keyword: string; /** 搜索关键字（必填） */
  groups: BastionGroup[]; /** 分组列表（必填） */
  groupFilter?: string; /** 选中的分组筛选（可选） */
  statusFilter?: string; /** 选中的在线状态筛选（可选） */
  loading: boolean; /** 列表加载中状态（必填） */
  onKeywordChange: (v: string) => void; /** 关键字输入变更回调（必填） */
  onGroupChange: (v?: string) => void; /** 分组筛选变更回调（必填） */
  onStatusChange: (v?: string) => void; /** 在线状态筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onAdd: () => void; /** 点击添加主机按钮回调（必填） */
  onImport: () => void; /** 点击导入清单按钮回调（必填） */
  onExport: () => void; /** 点击导出清单按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
  onManageGroups: () => void; /** 点击分组管理按钮回调（必填） */
}

export default function BastionToolbar({
  keyword,
  groups,
  groupFilter,
  statusFilter,
  loading,
  onKeywordChange,
  onGroupChange,
  onStatusChange,
  onSearch,
  onAdd,
  onImport,
  onExport,
  onRefresh,
  onManageGroups,
}: Props) {
  return (
    <Space className="bastion-toolbar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按名称/地址/用户筛选"
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        style={{ width: 240 }}
      />
      <Select
        allowClear
        placeholder="按分组筛选"
        style={{ width: 180 }}
        value={groupFilter}
        onChange={onGroupChange}
        options={groups.map((g) => ({ value: g.uuid, label: g.name }))}
      />
      <Select
        allowClear
        placeholder="在线状态"
        style={{ width: 130 }}
        value={statusFilter}
        onChange={onStatusChange}
        options={[
          { value: "online", label: "在线" },
          { value: "offline", label: "离线" },
          { value: "unknown", label: "未知" },
        ]}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onAdd}>
        添加主机
      </Button>
      <Button icon={<ImportOutlined />} onClick={onImport}>
        导入清单
      </Button>
      <Button icon={<DownloadOutlined />} onClick={onExport}>
        导出清单
      </Button>
      <Button icon={<AppstoreOutlined />} onClick={onManageGroups}>
        分组管理
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh} loading={loading}>
        刷新
      </Button>
    </Space>
  );
}
