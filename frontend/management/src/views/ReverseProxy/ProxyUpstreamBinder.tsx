/** 代理上游绑定选择器 */
import { useState } from "react";
import { InputNumber, Select, Space, Switch, Table, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ProxyBindItem } from "@/types/manager/network/request";
import type { UpstreamItem } from "@/types/manager/network/response";

export interface BindRow extends ProxyBindItem {
  name?: string; /** 上游名称（从上游列表补充，可选） */
  /** 后端节点 dial 汇总（host:port，空格分隔） */
  dial?: string;
}

interface ProxyUpstreamBinderProps {
  upstreamList: UpstreamItem[]; /** 可选上游列表（必填） */
  value: BindRow[]; /** 当前已绑定的行数据（必填） */
  onChange: (rows: BindRow[]) => void; /** 绑定行变更回调（必填） */
}

export default function ProxyUpstreamBinder({
  upstreamList,
  value,
  onChange,
}: ProxyUpstreamBinderProps) {
  const [selectedIds, setSelectedIds] = useState<number[]>(
    value.map((r) => r.upstream_id),
  );

  const handleSelectChange = (ids: number[]) => {
    setSelectedIds(ids);
    const newRows: BindRow[] = ids.map((id) => {
      const existing = value.find((r) => r.upstream_id === id);
      const up = upstreamList.find((u) => u.id === id);
      return (
        existing || {
          upstream_id: id,
          weight: up?.weight || 1,
          backup: "off",
          name: up?.name,
          dial: up?.dial,
        }
      );
    });
    onChange(newRows);
  };

  const updateRow = (id: number, field: keyof BindRow, val: unknown) => {
    onChange(
      value.map((r) => (r.upstream_id === id ? { ...r, [field]: val } : r)),
    );
  };

  const columns: ColumnsType<BindRow> = [
    { title: "上游名称", dataIndex: "name", width: 140 },
    {
      title: "后端节点",
      width: 220,
      render: (_, r) => <code>{r.dial || "-"}</code>,
    },
    {
      title: "权重",
      width: 120,
      render: (_, r) => (
        <InputNumber
          min={1}
          max={100}
          value={r.weight}
          size="small"
          onChange={(v) => updateRow(r.upstream_id, "weight", v || 1)}
        />
      ),
    },
    {
      title: "备用",
      width: 80,
      render: (_, r) => (
        <Switch
          size="small"
          checked={r.backup === "on"}
          onChange={(checked) =>
            updateRow(r.upstream_id, "backup", checked ? "on" : "off")
          }
        />
      ),
    },
  ];

  return (
    <div
      style={{
        marginTop: 8,
        borderTop: "1px solid var(--motrix-border)",
        paddingTop: 16,
      }}
    >
      <Space style={{ marginBottom: 8 }}>
        <span style={{ fontWeight: 500 }}>上游绑定</span>
        <Tag color="blue">{selectedIds.length} 个</Tag>
      </Space>
      <Select
        mode="multiple"
        placeholder="从已启用的上游中选择"
        value={selectedIds}
        onChange={handleSelectChange}
        options={upstreamList.map((u) => ({
          value: u.id,
          label: u.dial ? `${u.name} (${u.dial})` : u.name,
        }))}
        style={{ width: "100%", marginBottom: 12 }}
      />
      {value.length > 0 && (
        <Table<BindRow>
          rowKey="upstream_id"
          columns={columns}
          dataSource={value}
          pagination={false}
          size="small"
        />
      )}
    </div>
  );
}
