/** 端口监控列表列定义与状态展示映射 */
import { Button, Space, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ListeningPort } from "@/types/port/response";

/** 防火墙放行状态展示映射 */
export const firewallMeta: Record<string, { color: string; text: string }> = {
  allowed: { color: "green", text: "已放行" },
  denied: { color: "red", text: "已拒绝" },
  unknown: { color: "orange", text: "未放行" },
  disabled: { color: "default", text: "防火墙未启用" },
  none: { color: "default", text: "无防火墙" },
};

/** 协议标签颜色 */
export const protocolColor: Record<string, string> = {
  tcp: "blue",
  udp: "purple",
};

export function PortColumns(
  openDetail: (record: ListeningPort) => void,
): ColumnsType<ListeningPort> {
  return [
    {
      title: "端口",
      dataIndex: "port",
      width: 90,
      sorter: (a, b) => a.port - b.port,
      render: (v: number) => <strong>{v}</strong>,
    },
    {
      title: "协议",
      dataIndex: "protocol",
      width: 90,
      filters: [
        { text: "TCP", value: "tcp" },
        { text: "UDP", value: "udp" },
      ],
      onFilter: (value, record) => record.protocol === value,
      render: (v: string) => (
        <Tag color={protocolColor[v] || "default"}>{v.toUpperCase()}</Tag>
      ),
    },
    {
      title: "监听地址",
      dataIndex: "address",
      width: 180,
      render: (v: string, record) => (
        <Space size={4}>
          <span>{v}</span>
          {record.expose && <Tag color="volcano">对外</Tag>}
        </Space>
      ),
    },
    {
      title: "进程",
      dataIndex: "process",
      width: 150,
      render: (v: string, record) =>
        record.pid ? (
          <Space size={4}>
            <span>{v}</span>
            <Tag>PID {record.pid}</Tag>
          </Space>
        ) : (
          <Tag>未知</Tag>
        ),
    },
    {
      title: "进程路径",
      dataIndex: "path",
      render: (v: string) => <span className="pm-path">{v || "-"}</span>,
    },
    {
      title: "用户",
      dataIndex: "user",
      width: 100,
      render: (v: string) => v || "-",
    },
    {
      title: "防火墙",
      dataIndex: "firewall",
      width: 120,
      filters: [
        { text: "已放行", value: "allowed" },
        { text: "未放行", value: "unknown" },
        { text: "已拒绝", value: "denied" },
      ],
      onFilter: (value, record) => record.firewall === value,
      render: (v: string, record) => {
        const meta = firewallMeta[v] || { color: "default", text: v || "-" };
        return (
          <Space size={4}>
            <Tag color={meta.color}>{meta.text}</Tag>
            {record.expose && !record.firewall_ok && v === "unknown" && (
              <Tag color="red">风险</Tag>
            )}
          </Space>
        );
      },
    },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, record) => (
        <Button type="link" size="small" onClick={() => openDetail(record)}>
          详情
        </Button>
      ),
    },
  ];
}
