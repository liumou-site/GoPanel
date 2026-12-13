/** 网站详情抽屉 */
import { useEffect, useState } from "react";
import {
  Button,
  Descriptions,
  Drawer,
  Table,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { LinkOutlined } from "@ant-design/icons";
import { getAccessSettings } from "@/api/access_settings";
import type { ProxyDetailResult } from "@/types/manager/network/proxy";
import { buildProxyVisitUrl } from "@/utils/accessUrl";
import { formatDateTime } from "@/utils/format";
import { siteTypeMap } from "./ProxyColumns";
import { DeployTargetTag } from "./ServerMeta";
import ProxyAdvancedSummary from "./ProxyAdvancedSummary";
import ProxyGatewaySection from "./ProxyGatewaySection";

/** 上游组负载均衡策略中文标签（只读展示，配置在上游管理中） */
const LOAD_BALANCE_LABELS: Record<string, string> = {
  round_robin: "轮询",
  ip_hash: "IP 哈希",
  least_conn: "最少连接",
  random: "随机",
};

interface ProxyDetailProps {
  open: boolean; /** 抽屉是否打开（必填） */
  detail: ProxyDetailResult | null; /** 网站详情数据（必填，null 表示未加载） */
  onClose: () => void; /** 关闭抽屉回调（必填） */
}

export default function ProxyDetail({
  open,
  detail,
  onClose,
}: ProxyDetailProps) {
  /** 系统设置访问地址：站点无域名时作为访问主机（失败则回退当前页面主机） */
  const [accessAddress, setAccessAddress] = useState("");
  useEffect(() => {
    getAccessSettings()
      .then((data) => setAccessAddress(data?.address || ""))
      .catch(() => setAccessAddress(""));
  }, []);

  const proxy = detail?.proxy;
  const visitUrl = proxy ? buildProxyVisitUrl(proxy, accessAddress) : null;
  const visitTip = !detail
    ? ""
    : proxy?.type === "tcp_udp"
      ? "TCP/UDP 四层代理无法通过浏览器访问"
      : !visitUrl
        ? "缺少可用域名或访问地址，无法拼接访问链接"
        : proxy?.status !== "enabled"
          ? "站点当前已停用，启用后可直接访问"
          : "";

  return (
    <Drawer
      title="网站详情"
      open={open}
      onClose={onClose}
      size={560}
      extra={
        <Tooltip title={visitTip || undefined}>
          <Button
            type="primary"
            size="small"
            icon={<LinkOutlined />}
            disabled={!visitUrl}
            href={visitUrl || undefined}
            target="_blank"
            rel="noreferrer noopener"
          >
            立即访问
          </Button>
        </Tooltip>
      }
    >
      {detail && (
        <>
          <Descriptions column={1} bordered size="small">
            <Descriptions.Item label="名称">
              {detail.proxy.name}
            </Descriptions.Item>{" "}
            <Descriptions.Item label="类型">
              {(() => {
                const t = siteTypeMap[detail.proxy.type] || siteTypeMap.reverse;
                return <Tag color={t.color}>{t.label}</Tag>;
              })()}
            </Descriptions.Item>
            <Descriptions.Item label="服务类型">
              <DeployTargetTag target={detail.proxy.deploy_target || ""} />
            </Descriptions.Item>
            <Descriptions.Item label="监听端口">
              {detail.proxy.listen_port}
            </Descriptions.Item>
            <Descriptions.Item label="域名">
              {detail.proxy.domain || "不限"}
            </Descriptions.Item>
            <Descriptions.Item label="路径">
              {detail.proxy.path}
            </Descriptions.Item>
            <Descriptions.Item label="协议">
              {detail.proxy.protocol}
            </Descriptions.Item>
            <Descriptions.Item label="SSL">
              {detail.proxy.ssl_enabled === "on"
                ? detail.proxy.ssl_auto === "on"
                  ? "启用 · 自动签发"
                  : detail.proxy.ssl_cert_uuid
                    ? `启用 · ${detail.proxy.ssl_cert_name || "引用证书"}`
                    : "启用 · 未选择证书"
                : "关闭"}
            </Descriptions.Item>
            <Descriptions.Item label="状态">
              {detail.proxy.status === "enabled" ? "启用" : "禁用"}
            </Descriptions.Item>
            <Descriptions.Item label="创建时间">
              {formatDateTime((detail.proxy.created || 0) * 1000)}
            </Descriptions.Item>
            <Descriptions.Item label="备注">
              {detail.proxy.remark || "-"}
            </Descriptions.Item>
          </Descriptions>
          <ProxyGatewaySection open={open} uuid={detail.proxy.uuid} />
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            绑定上游
          </div>
          {!detail.upstream ? (
            <Typography.Text type="secondary">
              未绑定上游（历史数据；反向代理必须绑定上游组）
            </Typography.Text>
          ) : (
            <Table
              rowKey="uuid"
              size="small"
              pagination={false}
              dataSource={[detail.upstream]}
              columns={[
                { title: "名称", dataIndex: "name" },
                {
                  title: "后端节点",
                  render: (_, r) => <code>{r.dial || "-"}</code>,
                },
                {
                  title: "负载均衡",
                  dataIndex: "load_balance",
                  width: 100,
                  render: (v: string) =>
                    LOAD_BALANCE_LABELS[v || "round_robin"] || v || "轮询",
                },
                {
                  title: "在线",
                  dataIndex: "online",
                  width: 70,
                  render: (v: string) => (
                    <Tag color={v === "on" ? "green" : "red"}>
                      {v === "on" ? "在线" : "离线"}
                    </Tag>
                  ),
                },
              ]}
            />
          )}
          <ProxyAdvancedSummary proxy={detail.proxy} />
        </>
      )}
    </Drawer>
  );
}
