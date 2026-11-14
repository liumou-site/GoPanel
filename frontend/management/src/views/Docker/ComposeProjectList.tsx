/** 编排项目左侧列表（自 ComposeTab 拆出，控制单文件行数） */
import { useState } from "react";
import { Button, Card, Empty, Input, Space, Tag } from "antd";
import { PlusOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import type { DockerComposeItem } from "@/types/docker/response";
import { formatRelativeTime } from "@/utils/format";
import { statusMeta } from "./composeMeta";

interface Props {
  projects: DockerComposeItem[];
  selected: string;
  loading: boolean;
  onSelect: (name: string) => void;
  onRefresh: () => void;
  onCreate: () => void;
}

export default function ComposeProjectList({
  projects,
  selected,
  loading,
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
      <Input
        allowClear
        prefix={<SearchOutlined />}
        placeholder="搜索编排项目名称 / 状态"
        value={keyword}
        onChange={(e) => setKeyword(e.target.value)}
        style={{ marginBottom: 10 }}
      />
      {visible.length === 0 && !loading && (
        <Empty
          description={query ? "未找到匹配的编排项目" : "暂无编排项目"}
        />
      )}
      {visible.map((p) => {
        const meta = statusMeta[p.status] || {
          color: "default",
          label: p.status,
        };
        const active = selected === p.name;
        return (
          <div
            key={p.name}
            onClick={() => onSelect(p.name)}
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
            <Tag color={meta.color} style={{ marginTop: 6 }}>
              {meta.label}（{p.running_count}/{p.container_count}）
            </Tag>
          </div>
        );
      })}
    </Card>
  );
}
