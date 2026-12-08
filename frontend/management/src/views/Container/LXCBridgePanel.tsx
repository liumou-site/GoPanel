/** LXC 网络页：宿主机桥接口只读视图。
 *
 * LXC 没有 Docker 那种「引擎内网络对象」，容器网卡直接桥在宿主机桥接口上
 * （PVE 下为 vmbr0）。所以这里展示桥本身：地址、状态、接了哪些容器，并提供
 * 手动配置指引，不提供创建 / 删除 / 接入入口（后端也会拒绝）。
 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Space, Table, Tag, Tooltip, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { ReloadOutlined } from "@ant-design/icons";
import { getLXCBridges } from "@/api/lxc_network";
import type { LXCBridgeItem } from "@/types/container/lxc_network";

const columns: ColumnsType<LXCBridgeItem> = [
  {
    title: "桥接口",
    dataIndex: "name",
    width: 180,
    render: (_: unknown, row) => (
      <Space size={6}>
        <span style={{ fontFamily: "monospace" }}>{row.name}</span>
        {row.default_route ? (
          <Tooltip title="承载默认路由，创建容器时优先推荐">
            <Tag color="blue">默认路由</Tag>
          </Tooltip>
        ) : null}
      </Space>
    ),
  },
  {
    title: "状态",
    dataIndex: "state",
    width: 90,
    render: (state: string) =>
      state === "up" ? (
        <Tag color="green">up</Tag>
      ) : (
        <Tag>{state || "unknown"}</Tag>
      ),
  },
  {
    title: "IPv4 地址",
    dataIndex: "ipv4",
    width: 220,
    render: (ips: string[]) =>
      ips.length ? (
        ips.join("、")
      ) : (
        <span style={{ color: "#999" }}>未配置</span>
      ),
  },
  {
    title: "接入容器",
    dataIndex: "container_count",
    width: 110,
    render: (count: number, row) =>
      count > 0 ? (
        <Tooltip title={row.containers.join("、")}>
          <Tag color="geekblue">{count} 个</Tag>
        </Tooltip>
      ) : (
        <span style={{ color: "#999" }}>0</span>
      ),
  },
  { title: "MAC", dataIndex: "mac", width: 190 },
  { title: "MTU", dataIndex: "mtu", width: 90 },
];

export default function LXCBridgePanel() {
  const [rows, setRows] = useState<LXCBridgeItem[]>([]);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getLXCBridges());
    } catch (err) {
      message.error(reportError(err, "加载宿主机桥接口失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const running = rows.filter((r) => r.state === "up").length;

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="LXC 网络即宿主机桥接口"
        description="容器网卡直接桥到宿主机的 Linux 桥（如 vmbr0），面板只读展示桥的地址与接入容器；创建、修改、删除桥请使用系统网络设置完成。"
      />
      <Space style={{ marginBottom: 12 }} wrap>
        <Tag color="blue">{rows.length} 个桥</Tag>
        <Tag color="green">{running} 个 up</Tag>
        {rows.some((r) => r.default_route) ? (
          <Tag color="geekblue">
            默认路由桥：
            {rows.find((r) => r.default_route)?.name}
          </Tag>
        ) : null}
        <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
          刷新
        </Button>
      </Space>
      <Table
        rowKey="name"
        columns={columns}
        dataSource={rows}
        loading={loading}
        size="small"
        pagination={false}
        locale={{
          emptyText:
            "宿主机未发现桥接口（纯 Docker 主机或未配置 Linux bridge）",
        }}
      />
    </div>
  );
}
