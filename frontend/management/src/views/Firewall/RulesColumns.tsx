/** 防火墙规则表列定义（与 RulesTab 分离，便于后续加列） */
import { Button, Popconfirm, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined } from "@ant-design/icons";
import type { FirewallRule } from "@/types/firewall/response";

const actionColor: Record<string, string> = {
  allow: "green",
  deny: "red",
  reject: "orange",
};

const actionText: Record<string, string> = {
  allow: "放行",
  deny: "拒绝",
  reject: "拒绝(ICMP)",
};

interface RuleColumnProps {
  /** 删除回调（必填，综合视图下按行所属节点执行） */
  onDelete: (rule: FirewallRule) => void;
  /** 是否展示「节点」列（综合视图下需要标明每条规则属于哪台机器） */
  showNode?: boolean;
}

/** 构建规则表列（删除动作由调用方注入） */
export function buildRuleColumns({
  onDelete,
  showNode,
}: RuleColumnProps): ColumnsType<FirewallRule> {
  const nodeColumn: ColumnsType<FirewallRule>[number] = {
    title: "节点",
    dataIndex: "node_name",
    key: "node_name",
    width: 130,
    render: (value: string) => (
      <Tag color={!value || value === "主节点" ? "default" : "blue"}>
        {value || "主节点"}
      </Tag>
    ),
  };

  return [
    ...(showNode ? [nodeColumn] : []),
    {
      title: "动作",
      dataIndex: "action",
      width: 110,
      render: (v: string) => (
        <Tag color={actionColor[v] || "default"}>{actionText[v] || v}</Tag>
      ),
    },
    {
      title: "方向",
      dataIndex: "direction",
      width: 80,
      render: (v: string) => (v === "out" ? "出站" : v === "in" ? "入站" : "—"),
    },
    {
      title: "协议",
      dataIndex: "protocol",
      width: 80,
      render: (v?: string) => v || "全部",
    },
    {
      title: "端口",
      dataIndex: "port",
      width: 130,
      render: (v?: string) => v || "全部",
    },
    { title: "来源", dataIndex: "source", render: (v?: string) => v || "任意" },
    { title: "目标", dataIndex: "dest", render: (v?: string) => v || "任意" },
    {
      // iptables 的原始目标：自定义链跳转（DOCKER）、MASQUERADE 等
      // 不产生放行/拒绝的规则靠它才看得懂；普通 ACCEPT/DROP 与「动作」列重复，不再展示
      title: "原始目标",
      dataIndex: "target",
      width: 120,
      render: (v: string, record) => (record.action ? "—" : v || "—"),
    },
    {
      title: "区域/表链",
      dataIndex: "zone",
      width: 140,
      render: (v?: string) => v || "—",
    },
    {
      // 规则可能只写进了持久化配置、还没进内核，或防火墙本身没启用：
      // 这两种情况下列表里的规则「看着有、其实不管用」，必须显式标出来
      title: "生效状态",
      dataIndex: "status",
      width: 130,
      render: (v: string, record) => {
        const configured = v === "configured";
        return (
          <Tooltip title={record.status_note || undefined}>
            <Tag color={configured ? "orange" : "green"}>
              {configured ? "已配置未生效" : "已生效"}
            </Tag>
          </Tooltip>
        );
      },
    },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, record) => (
        <Popconfirm
          title="确定删除该规则吗？"
          description="删除后立即生效，请确认不会影响当前连接"
          onConfirm={() => onDelete(record)}
        >
          <Button type="link" danger size="small" icon={<DeleteOutlined />}>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];
}
