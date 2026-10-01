/** 端口监控筛选栏：协议 / 关键字 / 查询 / 刷新 */

import { Button, Input, Select } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";

interface PortFiltersProps {
  protocol: string; /** 当前选中的协议筛选（必填） */
  keyword: string; /** 搜索关键字（必填） */
  loading: boolean; /** 加载中状态（必填） */
  onProtocolChange: (value: string) => void; /** 协议筛选变更回调（必填） */
  onKeywordChange: (value: string) => void; /** 关键字输入变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function PortFilters({
  protocol,
  keyword,
  loading,
  onProtocolChange,
  onKeywordChange,
  onSearch,
  onRefresh,
}: PortFiltersProps) {
  return (
    <div className="pm-filter-bar">
      <Select
        value={protocol}
        style={{ width: 130 }}
        onChange={onProtocolChange}
        options={[
          { value: "", label: "全部协议" },
          { value: "tcp", label: "TCP" },
          { value: "udp", label: "UDP" },
        ]}
      />
      <Input
        placeholder="按端口 / 地址 / 进程 / 路径过滤"
        style={{ width: 280 }}
        value={keyword}
        allowClear
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
      />
      <Button icon={<SearchOutlined />} onClick={onSearch}>
        查询
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh} loading={loading}>
        刷新
      </Button>
    </div>
  );
}
