/** 端口监控详情抽屉：监听详情 + 命中的防火墙规则 */
import { Descriptions, Drawer, Table, Tag } from "antd";
import type { ListeningPort, PortFirewallRule } from "@/types/port/response";
import { firewallMeta } from "./PortColumns";

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: ListeningPort | null; /** 端口监听详情数据（必填） */
  rules: PortFirewallRule[]; /** 命中的防火墙规则列表（必填） */
  loading: boolean; /** 规则加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function PortDetailDrawer({
  open,
  detail,
  rules,
  loading,
  onClose,
}: Props) {
  return (
    <Drawer
      title={
        detail
          ? `端口详情 ${detail.address}:${detail.port}/${detail.protocol}`
          : "端口详情"
      }
      open={open}
      width={620}
      onClose={onClose}
    >
      {detail && (
        <>
          <Descriptions column={1} size="small" bordered>
            <Descriptions.Item label="端口">{detail.port}</Descriptions.Item>
            <Descriptions.Item label="协议">
              {detail.protocol.toUpperCase()}
            </Descriptions.Item>
            <Descriptions.Item label="监听地址">
              {detail.address}（{detail.family}）
            </Descriptions.Item>
            <Descriptions.Item label="对外暴露">
              {detail.expose ? "是" : "否"}
            </Descriptions.Item>
            <Descriptions.Item label="进程号">
              {detail.pid || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="进程名">
              {detail.process || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="进程路径">
              <span className="pm-path">{detail.path || "-"}</span>
            </Descriptions.Item>
            <Descriptions.Item label="启动命令">
              <span className="pm-cmdline">{detail.cmdline || "-"}</span>
            </Descriptions.Item>
            <Descriptions.Item label="所属用户">
              {detail.user || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="防火墙">
              <Tag
                color={
                  (firewallMeta[detail.firewall] || { color: "default" }).color
                }
              >
                {
                  (firewallMeta[detail.firewall] || { text: detail.firewall })
                    .text
                }
              </Tag>
              {detail.firewall_id && <Tag>{detail.firewall_id}</Tag>}
            </Descriptions.Item>
          </Descriptions>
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
        </>
      )}
    </Drawer>
  );
}
