/** 端口转发表列定义（与 ForwardsTab 分离，便于控制单文件行数） */
import { Button, Popconfirm, Switch, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined } from "@ant-design/icons";
import type { PortForward } from "@/types/firewall/response";

/** 运行状态 → 标签色与文案 */
function statusTag(status: string) {
  switch (status) {
    case "running":
      return <Tag color="green">运行中</Tag>;
    case "error":
      return <Tag color="red">异常</Tag>;
    default:
      return <Tag>已停止</Tag>;
  }
}

interface ForwardColumnProps {
  /** 删除回调（必填，综合视图下按行所属节点执行） */
  onDelete: (record: PortForward) => void;
  /** 启停回调（必填，综合视图下按行所属节点执行） */
  onOperate: (record: PortForward, checked: boolean) => void;
  /** 是否展示「节点」列（综合视图下需要标明每条规则属于哪台机器） */
  showNode?: boolean;
}

/** 构建转发规则表列 */
export function buildForwardColumns({
  onDelete,
  onOperate,
  showNode,
}: ForwardColumnProps): ColumnsType<PortForward> {
  const nodeColumn: ColumnsType<PortForward>[number] = {
    title: "节点",
    dataIndex: "node_name",
    key: "node_name",
    width: 130,
    render: (value: string) => (
      <Tag color={!value || value === "本机" ? "default" : "blue"}>
        {value || "本机"}
      </Tag>
    ),
  };

  return [
    ...(showNode ? [nodeColumn] : []),
    {
      title: "协议",
      dataIndex: "protocol",
      width: 70,
      render: (v: string) => <Tag>{v?.toUpperCase()}</Tag>,
    },
    {
      title: "源端口",
      dataIndex: "src_port",
      width: 80,
      render: (v: string) => <b>{v}</b>,
    },
    {
      title: "目标",
      render: (_, r) => (
        <span>
          {r.dst_ip || "127.0.0.1"}:{r.dst_port}
        </span>
      ),
    },
    {
      title: "类型",
      dataIndex: "local",
      width: 90,
      render: (v: boolean) =>
        v ? (
          <Tag color="blue">本机</Tag>
        ) : (
          <Tag color="geekblue">其他服务器</Tag>
        ),
    },
    {
      title: "入口网卡",
      dataIndex: "in_iface",
      width: 90,
      render: (v?: string) => v || "全部",
    },
    {
      title: "恢复方式",
      dataIndex: "persist_mode",
      width: 110,
      render: (v: string) =>
        v === "systemd" ? (
          <Tag color="purple">systemd unit</Tag>
        ) : (
          <Tag color="orange">面板托管</Tag>
        ),
    },
    { title: "备注", dataIndex: "remark", render: (v?: string) => v || "-" },
    {
      title: "状态",
      dataIndex: "status",
      width: 90,
      render: (v: string) => statusTag(v),
    },
    {
      title: "启用",
      dataIndex: "enabled",
      width: 70,
      render: (v: boolean, r) => (
        <Switch
          size="small"
          checked={v}
          onChange={(checked) => onOperate(r, checked)}
        />
      ),
    },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, r) => (
        <Popconfirm
          title="确定删除该转发规则吗？"
          description="删除后源端口立即释放，转发链路随之撤销"
          onConfirm={() => onDelete(r)}
        >
          <Button type="link" danger size="small" icon={<DeleteOutlined />}>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];
}
