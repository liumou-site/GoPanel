/** 网站列表搜索工具栏（自 ReverseProxy/index.tsx 拆分） */
import { useEffect, useState } from "react";
import { Button, Card, Input, Select, Space } from "antd";
import { SearchOutlined } from "@ant-design/icons";
import { getProxyTargets } from "@/api/proxy";
import { siteTypeMap } from "./ProxyColumns";

/** 列表筛选条件（与 useProxy 保持一致：名称/域名模糊匹配，类型/状态/落盘服务精确匹配） */
export interface ProxyFilters {
  name: string; /** 代理名称模糊搜索关键字 */
  type?: string; /** 代理类型精确筛选（可选） */
  status?: string; /** 运行状态精确筛选（可选） */
  domain: string; /** 域名模糊搜索关键字 */
  target?: string; /** 落盘目标键精确筛选（如 caddy@native，可选） */
}

interface Props {
  filters: ProxyFilters; /** 当前筛选条件（必填） */
  onFiltersChange: (
    filters: ProxyFilters,
  ) => void; /** 筛选条件变更回调（必填） */
  onSearch: () => void; /** 点击搜索按钮回调（必填） */
  onReset: () => void; /** 点击重置按钮回调（必填） */
  /** 是否综合视图（显示节点筛选项） */
  isAll?: boolean;
  /** 可选受管节点（综合视图的筛选数据源） */
  nodes?: { uuid: string; name: string }[];
  /** 当前节点筛选值（空=全部节点） */
  nodeFilter?: string;
  /** 节点筛选变更回调 */
  onNodeFilterChange?: (value: string | undefined) => void;
}

export default function ProxyToolbar({
  filters,
  onFiltersChange,
  onSearch,
  onReset,
  isAll,
  nodes,
  nodeFilter,
  onNodeFilterChange,
}: Props) {
  /** 已安装的落盘目标服务（筛选下拉选项；探测失败时仅下拉为空，不阻断列表） */
  const [targetOptions, setTargetOptions] = useState<
    { value: string; label: string }[]
  >([]);

  useEffect(() => {
    getProxyTargets()
      .then((list) =>
        setTargetOptions(
          list
            .filter((t) => t.installed)
            .map((t) => ({
              value: t.key,
              label:
                t.run_mode === "docker"
                  ? `${t.display_name}（容器 ${t.container}）`
                  : `${t.display_name}（宿主机）`,
            })),
        ),
      )
      .catch(() => setTargetOptions([]));
  }, []);

  return (
    <Card style={{ marginBottom: 16 }}>
      <Space wrap>
        {isAll && (
          <Select
            placeholder="全部节点"
            value={nodeFilter}
            onChange={onNodeFilterChange}
            style={{ width: 180 }}
            allowClear
            options={[
              { value: "", label: "主节点" },
              ...(nodes || []).map((node) => ({
                value: node.uuid,
                label: node.name,
              })),
            ]}
          />
        )}
        <Input
          placeholder="按名称搜索"
          value={filters.name}
          onChange={(e) =>
            onFiltersChange({ ...filters, name: e.target.value })
          }
          onPressEnter={onSearch}
          style={{ width: 200 }}
          allowClear
        />
        <Input
          placeholder="按域名搜索"
          value={filters.domain}
          onChange={(e) =>
            onFiltersChange({ ...filters, domain: e.target.value })
          }
          onPressEnter={onSearch}
          style={{ width: 200 }}
          allowClear
        />
        <Select
          placeholder="网站类型"
          value={filters.type}
          onChange={(v) => onFiltersChange({ ...filters, type: v })}
          style={{ width: 140 }}
          allowClear
          options={Object.entries(siteTypeMap).map(([value, meta]) => ({
            value,
            label: meta.label,
          }))}
        />
        <Select
          placeholder="部署服务"
          value={filters.target}
          onChange={(v) => onFiltersChange({ ...filters, target: v })}
          style={{ width: 180 }}
          allowClear
          options={targetOptions}
        />
        <Select
          placeholder="状态"
          value={filters.status}
          onChange={(v) => onFiltersChange({ ...filters, status: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "enabled", label: "启用" },
            { value: "disabled", label: "禁用" },
          ]}
        />
        <Button type="primary" icon={<SearchOutlined />} onClick={onSearch}>
          搜索
        </Button>
        <Button onClick={onReset}>重置</Button>
      </Space>
    </Card>
  );
}
