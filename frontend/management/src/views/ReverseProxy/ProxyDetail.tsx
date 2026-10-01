/** 网站详情抽屉 */
import { Descriptions, Drawer, Table, Tag } from "antd";
import type { ProxyDetailResult } from "@/types/manager/network/response";
import { formatDateTime } from "@/utils/format";
import { siteTypeMap } from "./ProxyColumns";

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
  return (
    <Drawer title="网站详情" open={open} onClose={onClose} width={560}>
      {detail && (
        <>
          <Descriptions column={1} bordered size="small">
            <Descriptions.Item label="名称">
              {detail.proxy.name}
            </Descriptions.Item>
            <Descriptions.Item label="类型">
              {(() => {
                const t = siteTypeMap[detail.proxy.type] || siteTypeMap.reverse;
                return <Tag color={t.color}>{t.label}</Tag>;
              })()}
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
            <Descriptions.Item label="负载均衡">
              {detail.proxy.load_balance}
            </Descriptions.Item>
            <Descriptions.Item label="SSL">
              {detail.proxy.ssl_enabled === "on" ? "启用" : "关闭"}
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
          <div style={{ marginTop: 16, fontWeight: 500, marginBottom: 8 }}>
            已绑定上游（{detail.upstreams?.length || 0}）
          </div>
          <Table
            rowKey="id"
            size="small"
            pagination={false}
            dataSource={detail.upstreams || []}
            columns={[
              { title: "名称", dataIndex: "name" },
              {
                title: "后端节点",
                render: (_, r) => <code>{r.dial || "-"}</code>,
              },
              { title: "权重", dataIndex: "weight", width: 70 },
              {
                title: "备用",
                dataIndex: "backup",
                width: 70,
                render: (v: string) => (v === "on" ? "是" : "否"),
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
        </>
      )}
    </Drawer>
  );
}
