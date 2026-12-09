/** Docker 卷标签页 — 名称 / 挂载点搜索 + 创建卷 / 清理 / 刷新 */
import { Button, Input, Space } from "antd";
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
  onSearch: () => void; /** 提交搜索回调（必填） */
  onRefresh: () => void; /** 刷新列表回调（必填） */
  onCreate: () => void; /** 打开创建卷弹窗回调（必填） */
  onClean: () => void; /** 打开未使用卷清理弹窗回调（必填） */
}

export default function VolumeToolbar({
  engine,
  onEngineChange,
  keyword,
  onKeywordChange,
  onSearch,
  onRefresh,
  onCreate,
  onClean,
}: Props) {
  return (
    <Space className="docker-filter-bar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按卷名 / 挂载点筛选"
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        allowClear
        style={{ width: 240 }}
      />
      <EngineFilterSelect value={engine} onChange={onEngineChange} />
      <Button onClick={onSearch}>查询</Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onCreate}>
        创建卷
      </Button>
      <Button
        danger
        icon={<ClearOutlined />}
        onClick={onClean}
        title="批量清理未被任何容器引用的数据卷"
      >
        清理未使用卷
      </Button>
    </Space>
  );
}
