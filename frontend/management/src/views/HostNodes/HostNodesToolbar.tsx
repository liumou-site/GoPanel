/** 主机节点工具栏：名称 / 状态筛选 + 生成注册命令 / 检查 / 升级 / 刷新 */

import { Button, Input, Popconfirm, Select, Space, Tooltip } from "antd";
import {
  CloudDownloadOutlined,
  CodeOutlined,
  ReloadOutlined,
  SearchOutlined,
  SyncOutlined,
} from "@ant-design/icons";

interface HostNodesToolbarProps {
  searchName: string; /** 节点名称搜索关键字（必填） */
  statusFilter?: string; /** 在线状态筛选（可选） */
  checking: boolean; /** 检查全部节点中状态（必填） */
  checkingUpgrade: boolean; /** 检查更新中状态（必填） */
  upgrading: boolean; /** 批量升级下发中状态（必填） */
  selectedCount: number; /** 已勾选的节点数（决定批量升级的目标范围） */
  onSearchNameChange: (value: string) => void; /** 名称搜索变更回调（必填） */
  onStatusChange: (
    value: string | undefined,
  ) => void; /** 状态筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onIssueCommand: () => void; /** 点击生成注册命令按钮回调（必填） */
  onCheckAll: () => void; /** 点击检查全部节点按钮回调（必填） */
  onCheckUpgrade: () => void; /** 点击检查更新按钮回调（必填） */
  onUpgrade: () => void; /** 点击批量升级按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function HostNodesToolbar({
  searchName,
  statusFilter,
  checking,
  checkingUpgrade,
  upgrading,
  selectedCount,
  onSearchNameChange,
  onStatusChange,
  onSearch,
  onIssueCommand,
  onCheckAll,
  onCheckUpgrade,
  onUpgrade,
  onRefresh,
}: HostNodesToolbarProps) {
  const upgradeLabel = selectedCount
    ? `批量更新 Agent (${selectedCount})`
    : "批量更新可升级节点";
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
      <Tooltip title="生成一枚注册令牌并给出注册命令；在子节点上执行该命令，节点会把自己注册进来">
        <Button type="primary" icon={<CodeOutlined />} onClick={onIssueCommand}>
          生成注册命令
        </Button>
      </Tooltip>
      <Button onClick={onCheckAll} loading={checking}>
        检查全部节点
      </Button>
      <Tooltip title="向每台在线节点查询一次发布源，刷新「最新版本 / 可升级」两列">
        <Button
          icon={<SyncOutlined />}
          loading={checkingUpgrade}
          onClick={onCheckUpgrade}
        >
          检查更新
        </Button>
      </Tooltip>
      <Popconfirm
        title={
          selectedCount
            ? `升级已勾选的 ${selectedCount} 台节点？`
            : "升级所有「在线且可升级」的节点？"
        }
        description={
          selectedCount
            ? "将在各节点后台下载升级包，完成后自动重启面板（期间节点短暂不可用）。"
            : "未勾选任何节点：将只对已检查出「可升级」的在线节点下发指令，未检查过的节点不受影响。"
        }
        onConfirm={onUpgrade}
      >
        <Button
          type="primary"
          ghost
          icon={<CloudDownloadOutlined />}
          loading={upgrading}
        >
          {upgradeLabel}
        </Button>
      </Popconfirm>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
    </Space>
  );
}
