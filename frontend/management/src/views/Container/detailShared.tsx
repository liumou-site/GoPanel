/** Docker 详情抽屉公用小工具（状态配色 / 时间与字节格式化 / 字符串列表 / 内嵌小表） */
import { Empty, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ReactNode } from "react";
import { formatDateTime } from "@/utils/format";

const { Text } = Typography;

/** 容器状态标签配色（running 绿 / paused 橙 / exited 红） */
export const stateColor = (state: string) =>
  state === "running"
    ? "green"
    : state === "paused"
      ? "orange"
      : state === "exited"
        ? "red"
        : "default";

/** Docker 返回的时间串：RFC3339 原样交给 dayjs；零值（0001-01-01）与空串显示 "-" */
export const detailTime = (value?: string): string => {
  if (!value || value.startsWith("0001-01-01")) return "-";
  return formatDateTime(value);
};

/** 字节数格式化为人类可读大小（B/KB/MB/GB/TB） */
export const formatBytes = (bytes: number): string => {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = bytes;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
};

/** 用量类数值（-1 表示后端未统计到）转展示文本 */
export const usageNumber = (
  value: number,
  render: (v: number) => string = String,
): string => (value < 0 ? "未统计" : render(value));

/** 字符串列表展示（空态友好；copyable 时提供复制；asTag 时用 Tag 呈现） */
export function StringList(props: {
  title: string;
  items: string[];
  empty: string;
  copyable?: boolean;
  asTag?: boolean;
}) {
  const { title, items, empty, copyable, asTag } = props;
  return (
    <div>
      <h4>
        {title}（{items.length}）
      </h4>
      {items.length === 0 ? (
        <Empty description={empty} image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        items.map((item) =>
          asTag ? (
            <Tag key={item} style={{ marginBottom: 4 }}>
              {item}
            </Tag>
          ) : (
            <div key={item}>
              <Text code copyable={copyable}>
                {item}
              </Text>
            </div>
          ),
        )
      )}
    </div>
  );
}

/** 详情内嵌小表（统一标题计数、紧凑样式与空态） */
export function DetailTable<T extends object>(props: {
  title: string;
  rows: T[];
  columns: ColumnsType<T>;
  rowKey: (r: T) => string;
  empty: string;
  /** 标题已包含关联语义时（如子网状态紧随子网表）传 false 隐藏 */
  showTitle?: boolean;
  className?: string;
  loading?: boolean;
  /** 标题右侧的快捷操作（如从当前清单生成绑定组） */
  extra?: ReactNode;
}) {
  const {
    title,
    rows,
    columns,
    rowKey,
    empty,
    showTitle = true,
    className,
    loading,
    extra,
  } = props;
  return (
    <div className={className}>
      {showTitle &&
        (extra ? (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 8,
              marginBottom: 8,
            }}
          >
            <h4 style={{ margin: 0 }}>
              {title}（{rows.length}）
            </h4>
            {extra}
          </div>
        ) : (
          <h4>
            {title}（{rows.length}）
          </h4>
        ))}
      <Table<T>
        rowKey={rowKey}
        size="small"
        loading={loading}
        pagination={false}
        dataSource={rows}
        columns={columns}
        locale={{ emptyText: empty }}
      />
    </div>
  );
}
