/** 端口监控详情抽屉：监听详情 + 一键放行 + 命中的防火墙规则 */
import { Descriptions, Drawer, Tag } from "antd";
import type {
  ListeningPort,
  PortFirewallRule,
  PortFirewallStatus,
} from "@/types/port/response";
import PortDetailFooter from "./PortDetailFooter";
import PortDetailRules from "./PortDetailRules";
import { firewallMeta } from "./PortColumns";

interface Props {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: ListeningPort | null; /** 端口监听详情数据（必填） */
  rules: PortFirewallRule[]; /** 命中的防火墙规则列表（必填） */
  loading: boolean; /** 规则加载中状态（必填） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
  firewall?: PortFirewallStatus | null; /** 防火墙状态（决定能否一键放行） */
  releasing?: boolean; /** 是否正在放行 */
  onRelease?: () => void; /** 一键放行回调 */
}

export default function PortDetailDrawer({
  open,
  detail,
  rules,
  loading,
  onClose,
  firewall,
  releasing,
  onRelease,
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
      footer={
        detail && onRelease ? (
          <PortDetailFooter
            detail={detail}
            firewall={firewall ?? null}
            releasing={Boolean(releasing)}
            onRelease={onRelease}
          />
        ) : null
      }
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
          <PortDetailRules rules={rules} loading={loading} />
        </>
      )}
    </Drawer>
  );
}
