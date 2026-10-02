/** SSL 证书列表筛选工具栏 */
import { Button, Input, Select, Space } from "antd";
import {
  ImportOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";

interface Props {
  keyword: string; /** 搜索关键字（必填） */
  onKeywordChange: (v: string) => void; /** 关键字变更回调（必填） */
  onSourceChange: (v: string) => void; /** 来源筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
  onAdd: () => void; /** 点击签发证书按钮回调（必填） */
  onImport: () => void; /** 点击导入证书按钮回调（必填） */
}

export default function CertificateToolbar({
  keyword,
  onKeywordChange,
  onSourceChange,
  onSearch,
  onRefresh,
  onAdd,
  onImport,
}: Props) {
  return (
    <Space style={{ marginBottom: 16 }} wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按名称或域名筛选"
        value={keyword}
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
        style={{ width: 220 }}
      />
      <Select
        placeholder="来源"
        allowClear
        style={{ width: 170 }}
        options={[
          { value: "internal", label: "私有 CA 签发" },
          { value: "acme", label: "云平台签发" },
          { value: "manual", label: "手工导入" },
        ]}
        onChange={(v) => onSourceChange(v || "")}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button icon={<ImportOutlined />} onClick={onImport}>
        导入证书
      </Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onAdd}>
        签发证书
      </Button>
    </Space>
  );
}
