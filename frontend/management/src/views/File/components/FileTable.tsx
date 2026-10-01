/** 文件列表表格：列定义 + 行选择 + 双击进入目录 */
import { Table, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { formatBytes, formatDateTime } from "@/utils/format";
import type { FileEntry } from "@/types/file";
import FileName from "./FileIcon";

interface Props {
  entries: FileEntry[]; /** 文件条目列表（必填） */
  loading: boolean; /** 加载中状态（必填） */
  selected: string[]; /** 选中的路径列表（必填） */
  onSelect: (paths: string[]) => void; /** 行选择变更回调（必填） */
  onEnterDir: (entry: FileEntry) => void; /** 双击进入目录回调（必填） */
  onOpen: (entry: FileEntry) => void; /** 双击打开文件回调（必填） */
}

export default function FileTable({
  entries,
  loading,
  selected,
  onSelect,
  onEnterDir,
  onOpen,
}: Props) {
  const columns: ColumnsType<FileEntry> = [
    {
      title: "名称",
      dataIndex: "name",
      render: (_: string, row: FileEntry) => (
        <FileName entry={row} onClick={onOpen} />
      ),
    },
    {
      title: "权限",
      dataIndex: "mode_octal",
      width: 90,
      render: (mode: string, row: FileEntry) => (
        <Tag title={row.mode}>{mode}</Tag>
      ),
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 110,
      render: (size: number, row: FileEntry) =>
        row.kind === "dir" ? "-" : formatBytes(size),
    },
    {
      title: "修改时间",
      dataIndex: "mod_time",
      width: 180,
      render: (value: string) => formatDateTime(value),
    },
  ];

  return (
    <Table
      size="small"
      rowKey="path"
      loading={loading}
      columns={columns}
      dataSource={entries}
      pagination={false}
      scroll={{ y: "calc(100vh - 380px)" }}
      rowSelection={{
        selectedRowKeys: selected,
        onChange: (keys) => onSelect(keys as string[]),
      }}
      onRow={(row) => ({
        onDoubleClick: () => {
          if (row.kind === "dir") onEnterDir(row);
          else onOpen(row);
        },
      })}
      locale={{ emptyText: loading ? "加载中..." : "目录为空" }}
    />
  );
}
