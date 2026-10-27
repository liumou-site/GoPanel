/** 实例列表筛选工具栏（搜索 / 类型 / 来源 / 刷新 / 新建） */
import { Button, Input, Select, Space } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";

const TYPE_OPTIONS = [
  { value: "mysql", label: "MySQL" },
  { value: "mariadb", label: "MariaDB" },
  { value: "postgresql", label: "PostgreSQL" },
  { value: "redis", label: "Redis" },
  { value: "mongodb", label: "MongoDB" },
];

const FROM_OPTIONS = [
  { value: "local", label: "本机容器" },
  { value: "host", label: "宿主机" },
  { value: "remote", label: "远程实例" },
];

export interface InstanceFilterBarProps {
  type?: string;
  from?: string;
  onKeyword: (v: string) => void;
  onType: (v?: string) => void;
  onFrom: (v?: string) => void;
  onRefresh: () => void;
  onCreate: () => void;
}

export default function InstanceFilterBar({
  type,
  from,
  onKeyword,
  onType,
  onFrom,
  onRefresh,
  onCreate,
}: InstanceFilterBarProps) {
  return (
    <Space style={{ marginBottom: 12 }} wrap>
      <Input.Search
        allowClear
        placeholder="实例名称/地址"
        style={{ width: 260 }}
        onSearch={onKeyword}
      />
      <Select
        allowClear
        placeholder="类型"
        style={{ width: 150 }}
        value={type}
        onChange={onType}
        options={TYPE_OPTIONS}
      />
      <Select
        allowClear
        placeholder="实例来源"
        style={{ width: 130 }}
        value={from}
        onChange={onFrom}
        options={FROM_OPTIONS}
      />
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={onCreate}>
        新建实例
      </Button>
    </Space>
  );
}
