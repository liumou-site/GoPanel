/** 上游列表筛选栏：名称 / 状态 / 在线状态 / 协议 / 后端节点 + 导入 / 导出 */

import { Button, Card, Input, Select, Space, Upload } from "antd";
import {
  DownloadOutlined,
  ExportOutlined,
  ImportOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import type { UpstreamFilters } from "@/hooks/useUpstream";

interface UpstreamToolbarProps {
  filters: UpstreamFilters; /** 当前筛选条件（必填） */
  onChange: (filters: UpstreamFilters) => void; /** 筛选条件变更回调（必填） */
  onSearch: () => void; /** 点击搜索按钮回调（必填） */
  onReset: () => void; /** 点击重置按钮回调（必填） */
  onImport: (file: File) => void; /** 导入 CSV 回调（必填） */
  onExport: () => void; /** 导出 CSV 回调（必填） */
  onTemplate: () => void; /** 下载导入模板回调（必填） */
  importing: boolean; /** 导入进行中（必填） */
}

export default function UpstreamToolbar({
  filters,
  onChange,
  onSearch,
  onReset,
  onImport,
  onExport,
  onTemplate,
  importing,
}: UpstreamToolbarProps) {
  const set = (patch: Partial<UpstreamFilters>) =>
    onChange({ ...filters, ...patch });

  return (
    <Card style={{ marginBottom: 16 }}>
      <Space wrap>
        <Input
          placeholder="按名称搜索"
          value={filters.name}
          onChange={(e) => set({ name: e.target.value })}
          onPressEnter={onSearch}
          style={{ width: 180 }}
          allowClear
        />
        <Input
          placeholder="按后端节点搜索"
          value={filters.node}
          onChange={(e) => set({ node: e.target.value })}
          onPressEnter={onSearch}
          style={{ width: 180 }}
          allowClear
        />
        <Select
          placeholder="状态"
          value={filters.status}
          onChange={(v) => set({ status: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "enabled", label: "启用" },
            { value: "disabled", label: "禁用" },
          ]}
        />
        <Select
          placeholder="在线状态"
          value={filters.online}
          onChange={(v) => set({ online: v })}
          style={{ width: 120 }}
          allowClear
          options={[
            { value: "on", label: "在线" },
            { value: "off", label: "离线" },
          ]}
        />
        <Select
          placeholder="节点协议"
          value={filters.protocol}
          onChange={(v) => set({ protocol: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "http", label: "HTTP" },
            { value: "https", label: "HTTPS" },
            { value: "tcp", label: "TCP" },
          ]}
        />
        <Button type="primary" icon={<SearchOutlined />} onClick={onSearch}>
          搜索
        </Button>
        <Button onClick={onReset}>重置</Button>
        <Upload
          accept=".csv"
          showUploadList={false}
          maxCount={1}
          customRequest={({ file }) => onImport(file as File)}
        >
          <Button icon={<ImportOutlined />} loading={importing}>
            导入
          </Button>
        </Upload>
        <Button icon={<ExportOutlined />} onClick={onExport}>
          导出
        </Button>
        <Button icon={<DownloadOutlined />} onClick={onTemplate}>
          模板
        </Button>
      </Space>
    </Card>
  );
}
