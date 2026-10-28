/** 端口详情里命中的防火墙规则列表 */
import { Table } from "antd";
import type { PortFirewallRule } from "@/types/port/response";

interface Props {
  /** 命中的防火墙规则（必填） */
  rules: PortFirewallRule[];
  /** 加载中状态（必填） */
  loading: boolean;
}

export default function PortDetailRules({ rules, loading }: Props) {
  return (
    <div style={{ marginTop: 24 }}>
      <h4>命中的防火墙规则</h4>
      <Table
        rowKey={(r) => r.id || r.raw}
        size="small"
        loading={loading}
        dataSource={rules}
        pagination={false}
        locale={{ emptyText: "未匹配到该端口的防火墙规则" }}
        columns={[
          { title: "动作", dataIndex: "action", width: 90 },
          { title: "协议", dataIndex: "protocol", width: 80 },
          { title: "端口", dataIndex: "port", width: 100 },
          {
            title: "来源",
            dataIndex: "source",
            render: (v?: string) => v || "任意",
          },
        ]}
      />
    </div>
  );
}
