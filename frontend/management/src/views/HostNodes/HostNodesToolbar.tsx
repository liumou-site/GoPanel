/** 主机节点工具栏：名称 / 状态筛选 + 新增 / 检查全部 / 刷新 */

import { Button, Input, Select, Space } from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";

interface HostNodesToolbarProps {
  searchName: string; /** 节点名称搜索关键字（必填） */
  statusFilter?: string; /** 在线状态筛选（可选） */
  checking: boolean; /** 检查全部节点中状态（必填） */
  onSearchNameChange: (value: string) => void; /** 名称搜索变更回调（必填） */
  onStatusChange: (
    value: string | undefined,
  ) => void; /** 状态筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onAdd: () => void; /** 点击新增节点按钮回调（必填） */
  onCheckAll: () => void; /** 点击检查全部节点按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function HostNodesToolbar({
  searchName,
  statusFilter,
  checking,
  onSearchNameChange,
  onStatusChange,
  onSearch,
  onAdd,
  onCheckAll,
  onRefresh,
}: HostNodesToolbarProps) {
  return (
    <Space style={{ marginBottom: 16 }} wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按节点名称筛选"
        value={searchName}
        onChange={(e) => onSearchNameChange(e.target.value)}
        onPressEnter={onSearch}
        style={{ width: 200 }}
        allowClear
      />
      <Select
        placeholder="在线状态"
        value={statusFilter}
        onChange={onStatusChange}
        style={{ width: 130 }}
        allowClear
        options={[
          { value: "online", label: "在线" },
          { value: "offline", label: "离线" },
          { value: "unknown", label: "未知" },
        ]}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onAdd}>
        新增节点
      </Button>
      <Button onClick={onCheckAll} loading={checking}>
        检查全部节点
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
    </Space>
  );
}
