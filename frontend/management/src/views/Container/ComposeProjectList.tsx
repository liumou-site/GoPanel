/** 编排项目左侧列表（自 ComposeTab 拆出，控制单文件行数）：引擎筛选 + 归属标签 */
import { useState } from "react";
import { Button, Card, Empty, Input, Space, Tag } from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import type { DockerComposeItem } from "@/types/container/response";
import { formatRelativeTime } from "@/utils/format";
import { statusMeta } from "./composeMeta";
import EngineFilterSelect from "./EngineFilterSelect";
import { ENGINE_LABELS } from "./engineFilterOptions";

interface Props {
  projects: DockerComposeItem[];
  /** 选中项目主键：endpoint::name（无 endpoint 时退化为 name） */
  selected: string;
  loading: boolean;
  engine: string;
  onEngineChange: (value: string) => void;
  onSelect: (key: string) => void;
  onRefresh: () => void;
  onCreate: () => void;
}

/** 编排项目主键：同名项目可能同时存在于不同引擎，不能只用 name。 */
export function composeProjectKey(p: {
  name: string;
  endpoint?: string;
}): string {
  return p.endpoint ? `${p.endpoint}::${p.name}` : p.name;
}

export default function ComposeProjectList({
  projects,
  selected,
  loading,
  engine,
  onEngineChange,
  onSelect,
  onRefresh,
  onCreate,
}: Props) {
  const [keyword, setKeyword] = useState("");
  const query = keyword.trim().toLowerCase();
  const visible = query
    ? projects.filter((p) => {
        const meta = statusMeta[p.status];
        return (
          p.name.toLowerCase().includes(query) ||
          (meta?.label || p.status).toLowerCase().includes(query)
        );
      })
    : projects;

  return (
    <Card
      size="small"
      style={{
        width: 320,
        flexShrink: 0,
        maxHeight: "calc(100vh - 200px)",
        overflow: "auto",
      }}
      title="编排项目"
      extra={
        <Space size={4}>
          <Button
            size="small"
            type="primary"
            icon={<PlusOutlined />}
            onClick={onCreate}
          >
            新建
          </Button>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            onClick={onRefresh}
            loading={loading}
          />
        </Space>
      }
    >
      <EngineFilterSelect
        value={engine}
        onChange={onEngineChange}
        placeholder="全部引擎"
      />
      <Input
        allowClear
        prefix={<SearchOutlined />}
        placeholder="搜索编排项目名称 / 状态"
        value={keyword}
        onChange={(e) => setKeyword(e.target.value)}
        style={{ marginTop: 10, marginBottom: 10 }}
      />
      {visible.length === 0 && !loading && (
        <Empty description={query ? "未找到匹配的编排项目" : "暂无编排项目"} />
      )}
      {visible.map((p) => {
        const meta = statusMeta[p.status] || {
          color: "default",
          label: p.status,
        };
        const key = composeProjectKey(p);
        const active = selected === key;
        const engineLabel = p.engine
          ? ENGINE_LABELS[p.engine as keyof typeof ENGINE_LABELS] || p.engine
          : "";
        return (
          <div
            key={key}
            onClick={() => onSelect(key)}
            style={{
              padding: "10px 12px",
              marginBottom: 8,
              borderRadius: 6,
              cursor: "pointer",
              border: `1px solid ${active ? "var(--accent)" : "var(--glass-border)"}`,
              background: active ? "rgba(0,165,239,0.08)" : "transparent",
            }}
          >
            <div style={{ fontWeight: 600, marginBottom: 4 }}>{p.name}</div>
            <div style={{ fontSize: 12, color: "var(--text-2)" }}>
              {p.running_count}/{p.container_count} 容器
              {p.created_at > 0 &&
                ` · 更新于 ${formatRelativeTime(p.created_at)}`}
            </div>
            <Space size={4} wrap style={{ marginTop: 6 }}>
              <Tag color={meta.color}>
                {meta.label}（{p.running_count}/{p.container_count}）
              </Tag>
              {engineLabel && (
                <Tag color="blue">
                  {engineLabel}
                  {p.owner ? `（${p.owner}）` : ""}
                </Tag>
              )}
            </Space>
          </div>
        );
      })}
    </Card>
  );
}
