/** Docker 网络标签页 — 名称搜索 / 驱动筛选 + 创建 / 清理 / 刷新 */
import { Button, Input, Select, Space } from "antd";
import {
  ClearOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import EngineFilterSelect from "./EngineFilterSelect";

interface Props {
  engine?: string;
  onEngineChange?: (value: string) => void;
  keyword: string; /** 搜索框当前值（必填） */
  onKeywordChange: (value: string) => void; /** 搜索框变更回调（必填） */
  driver?: string; /** 驱动筛选值（可选） */
  drivers: string[]; /** 可筛选的驱动列表（必填） */
  onDriverChange: (value?: string) => void; /** 驱动筛选变更回调（必填） */
  onSearch: () => void; /** 提交搜索回调（必填） */
  onRefresh: () => void; /** 刷新列表回调（必填） */
  onCreate: () => void; /** 打开创建网络弹窗回调（必填） */
  onClean: () => void; /** 打开未使用网络清理弹窗回调（必填） */
}

export default function NetworkToolbar({
  engine,
  onEngineChange,
  keyword,
  onKeywordChange,
  driver,
  drivers,
  onDriverChange,
  onSearch,
  onRefresh,
  onCreate,
  onClean,
}: Props) {
  return (
    <Space className="docker-filter-bar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按网络名 / 子网筛选"
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        allowClear
        style={{ width: 240 }}
      />
      <EngineFilterSelect value={engine} onChange={onEngineChange} />
      <Select
        placeholder="驱动"
        value={driver}
        onChange={onDriverChange}
        allowClear
        style={{ width: 140 }}
        options={drivers.map((d) => ({ value: d, label: d }))}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onCreate}>
        创建网络
      </Button>
      <Button
        danger
        icon={<ClearOutlined />}
        onClick={onClean}
        title="批量清理未接入任何容器的自定义网络"
      >
        清理未使用网络
      </Button>
    </Space>
  );
}
