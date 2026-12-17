/** Docker 构建器标签页工具栏：搜索 / 刷新 / 新建构建器 */
import { Button, Input, Space } from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";

interface Props {
  keyword: string;
  onKeywordChange: (value: string) => void;
  onSearch: () => void;
  onRefresh: () => void;
  onCreate: () => void;
}

export default function BuildersToolbar({
  keyword,
  onKeywordChange,
  onSearch,
  onRefresh,
  onCreate,
}: Props) {
  return (
    <Space className="docker-filter-bar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按名称 / 驱动 / 端点筛选"
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        allowClear
        style={{ width: 260 }}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onCreate}>
        新建构建器
      </Button>
    </Space>
  );
}
