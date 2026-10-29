/**
 * 敏感命令规则表
 *
 * 预置规则内置一批高危动作（删根、格式化、关机……），但**默认不启用**：
 * 拦命令会改变现有使用习惯，开关权交给管理员。启停即时保存，
 * 下一次建立会话生效。
 */
import { Space, Table, Tag, Tooltip, Typography } from "antd";
import type { BastionCommandRule } from "@/types/bastion/response";

export default function CommandRuleTable({
  rows,
  loading,
  onToggle,
  onEdit,
  onDelete,
}: {
  /** 规则列表 */
  rows: BastionCommandRule[];
  /** 加载中 */
  loading: boolean;
  /** 启停 */
  onToggle: (record: BastionCommandRule, enable: boolean) => void;
  /** 编辑 */
  onEdit: (record: BastionCommandRule) => void;
  /** 删除 */
  onDelete: (record: BastionCommandRule) => void;
}) {
  return (
    <Table
      rowKey="id"
      size="small"
      loading={loading}
      dataSource={rows}
      pagination={false}
      scroll={{ x: 720 }}
      columns={[
        {
          title: "命令 / 正则",
          dataIndex: "cmd",
          render: (v: string) => (
            <Typography.Text code copyable={{ text: v }}>
              {v}
            </Typography.Text>
          ),
        },
        {
          title: "匹配",
          dataIndex: "match",
          width: 100,
          render: (v: string) =>
            v === "regex" ? <Tag color="purple">正则</Tag> : <Tag>子串</Tag>,
        },
        {
          title: "备注",
          dataIndex: "remark",
          ellipsis: true,
        },
        {
          title: "来源",
          dataIndex: "builtin",
          width: 90,
          render: (v: boolean) =>
            v ? <Tag color="blue">系统预置</Tag> : <Tag>自定义</Tag>,
        },
        {
          title: "启用",
          dataIndex: "enable",
          width: 90,
          render: (v: boolean, record) => (
            <Tooltip title="拦截对下一次建立的会话生效">
              <a onClick={() => onToggle(record, !v)}>
                {v ? "已启用" : "未启用"}
              </a>
            </Tooltip>
          ),
        },
        {
          title: "操作",
          width: 130,
          render: (_: unknown, record) => (
            <Space size="small">
              <a onClick={() => onEdit(record)}>编辑</a>
              {!record.builtin && (
                <a
                  className="bastion-danger-link"
                  onClick={() => onDelete(record)}
                >
                  删除
                </a>
              )}
            </Space>
          ),
        },
      ]}
    />
  );
}
