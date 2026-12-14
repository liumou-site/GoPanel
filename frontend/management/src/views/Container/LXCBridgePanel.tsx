/** LXC 网络页：宿主机桥接口视图 + 一键创建 / 修复网络。
 *
 * LXC 没有 Docker 那种「引擎内网络对象」，容器网卡直接桥在宿主机桥接口上。
 * 云平台场景下仅创建桥还不够：必须补齐 iptables 的 FORWARD 放行和
 * MASQUERADE，否则容器能拿到 DHCP 地址却无法出站。这里给出自检与修复入口。
 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Space, Table, Tag, Tooltip, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  PlusOutlined,
  ReloadOutlined,
  PlusCircleOutlined,
} from "@ant-design/icons";
import {
  ensureLXCNetwork,
  getLXCBridges,
  getLXCNetworkStatus,
} from "@/api/lxc_network";
import type {
  LXCBridgeItem,
  LXCNetworkStatus,
} from "@/types/container/lxc_network";
import LXCBridgeAddModal from "./LXCBridgeAddModal";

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
  const [status, setStatus] = useState<LXCNetworkStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [ensuring, setEnsuring] = useState(false);
  const [addOpen, setAddOpen] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [bridges, net] = await Promise.all([
        getLXCBridges(),
        getLXCNetworkStatus("lxcbr0"),
      ]);
      setRows(bridges);
      setStatus(net);
    } catch (err) {
      message.error(reportError(err, "加载宿主机桥接口失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const repair = async () => {
    setEnsuring(true);
    try {
      const net = await ensureLXCNetwork({ bridge: "lxcbr0" });
      setStatus(net);
      message.success(
        net.ready ? "LXC 网络已就绪" : "网络已修复部分问题，请查看下方自检项",
      );
      await load();
    } catch (err) {
      message.error(reportError(err, "创建 / 修复 LXC 网络失败"));
    } finally {
      setEnsuring(false);
    }
  };

  const running = rows.filter((r) => r.state === "up").length;

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="LXC 网络即宿主机桥接口"
        description="容器网卡直接桥到宿主机的 Linux 桥（如 vmbr0 / lxcbr0）。云平台还需 iptables 放行与 NAT，面板已提供自检与一键修复。"
      />
      <Alert
        type={status?.ready ? "success" : "warning"}
        showIcon
        style={{ marginBottom: 12 }}
        message={status?.ready ? "lxcbr0 网络已就绪" : "lxcbr0 网络未就绪"}
        description={
          status?.ready
            ? "桥地址、DHCP、IPv4 转发、FORWARD 放行与 MASQUERADE 均正常。"
            : (status?.issues ?? ["正在检查宿主机网络..."]).join("；")
        }
        action={
          <Button
            size="small"
            type="primary"
            icon={<PlusCircleOutlined />}
            loading={ensuring}
            onClick={repair}
          >
            一键创建 / 修复
          </Button>
        }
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
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setAddOpen(true)}
        >
          添加网络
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
      <LXCBridgeAddModal
        open={addOpen}
        bridges={rows}
        onCancel={() => setAddOpen(false)}
        onCreated={() => {
          load();
        }}
      />
    </div>
  );
}
