/**
 * 历史命令审计表
 *
 * 所有命令行都会留痕（含未被拦截的），命中敏感规则的额外打「已拦截」标。
 * 这是「审计为主、拦截为辅」口径的前端形态：**记录是本页的主价值**。
 */
import { Input, Select, Space, Table, Tag, Tooltip } from "antd";
import type { BastionCommandHit } from "@/types/bastion/response";

/** 时间戳格式化（Unix 秒 → 本地时间） */
function fmtTime(ts: number): string {
  if (!ts) return "-";
  return new Date(ts * 1000).toLocaleString();
}

export default function CommandAuditTable({
  rows,
  total,
  loading,
  page,
  pageSize,
  keyword,
  blocked,
  onKeywordChange,
  onBlockedChange,
  onSearch,
  onPageChange,
}: {
  /** 数据 */
  rows: BastionCommandHit[];
  /** 总数 */
  total: number;
  /** 加载中 */
  loading: boolean;
  /** 当前页 */
  page: number;
  /** 每页条数 */
  pageSize: number;
  /** 关键字 */
  keyword: string;
  /** 拦截过滤（undefined 表示全部） */
  blocked?: boolean;
  /** 关键字变更 */
  onKeywordChange: (v: string) => void;
  /** 拦截过滤变更 */
  onBlockedChange: (v?: boolean) => void;
  /** 搜索 */
  onSearch: () => void;
  /** 翻页 */
  onPageChange: (p: number, ps: number) => void;
}) {
  return (
    <>
      <Space wrap style={{ marginBottom: 12 }}>
        <Input.Search
          allowClear
          style={{ width: 260 }}
          placeholder="按命令关键字过滤"
          value={keyword}
          onChange={(e) => onKeywordChange(e.target.value)}
          onSearch={onSearch}
        />
        <Select
          style={{ width: 160 }}
          value={blocked === undefined ? "all" : String(blocked)}
          onChange={(v) =>
            onBlockedChange(v === "all" ? undefined : v === "true")
          }
          options={[
            { label: "全部命令", value: "all" },
            { label: "仅被拦截", value: "true" },
            { label: "仅正常执行", value: "false" },
          ]}
        />
      </Space>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 900 }}
        pagination={{
          current: page,
          pageSize,
          total,
          showTotal: (t) => `共 ${t} 条`,
          onChange: onPageChange,
        }}
        columns={[
          {
            title: "时间",
            dataIndex: "created",
            width: 170,
            render: fmtTime,
          },
          { title: "操作者", dataIndex: "username", width: 120 },
          {
            title: "主机",
            dataIndex: "host_name",
            width: 150,
            render: (v: string, record) => (
              <Tooltip
                title={`${record.client_ip || "-"} → ${v || record.host_uuid}`}
              >
                {v || record.host_uuid}
              </Tooltip>
            ),
          },
          {
            title: "命令",
            dataIndex: "command",
            ellipsis: true,
            render: (v: string) => <code>{v}</code>,
          },
          {
            title: "状态",
            dataIndex: "blocked",
            width: 100,
            render: (v: boolean, record) =>
              v ? (
                <Tooltip
                  title={
                    record.rule_cmd ? `命中规则：${record.rule_cmd}` : undefined
                  }
                >
                  <Tag color="red">已拦截</Tag>
                </Tooltip>
              ) : (
                <Tag color="green">已执行</Tag>
              ),
          },
          {
            title: "会话",
            dataIndex: "session_id",
            width: 130,
            ellipsis: true,
            render: (v: string) => <Tooltip title={v}>{v.slice(0, 8)}</Tooltip>,
          },
        ]}
      />
    </>
  );
}
