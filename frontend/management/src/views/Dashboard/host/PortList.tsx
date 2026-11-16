/**
 * 主机监听端口列表（端口号 / 协议 / 监听地址 / 关联进程号与进程路径）
 *
 * 数据来源：GET /manager/system/ports（支持服务端按协议与关键字筛选）。
 * 筛选条件变化时重新请求，保证列表与统计口径一致（统计由后端按筛选结果计算）。
 */
import { useCallback, useEffect, useState } from "react";
import { Card, Empty, Input, Select, Space, Table, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { getHostPorts } from "@/api/system";
import type { PortProcess, PortRecord } from "@/types/system/response";
import { reportError } from "@/utils/error";

/** 协议筛选项（tcp / udp 同时包含对应的 IPv6 监听项） */
const PROTOCOL_OPTIONS = [
  { value: "", label: "全部协议" },
  { value: "tcp", label: "TCP" },
  { value: "tcp6", label: "TCP6" },
  { value: "udp", label: "UDP" },
  { value: "udp6", label: "UDP6" },
];

/** 协议标签配色 */
const protocolColor: Record<string, string> = {
  tcp: "blue",
  tcp6: "geekblue",
  udp: "green",
  udp6: "cyan",
};

/** 进程信息单元格：进程号 + 进程名，悬浮展示可执行文件路径与命令行 */
function ProcessCell({ processes }: { processes?: PortProcess[] }) {
  const list = processes ?? [];
  if (list.length === 0) {
    return (
      <Tooltip title="未能关联到进程（进程已退出或权限不足）">
        <span className="port-process--unknown">未关联</span>
      </Tooltip>
    );
  }
  return (
    <Space orientation="vertical" size={2}>
      {list.map((proc) => (
        <span key={`${proc.pid}-${proc.path}`} className="port-process">
          <Tag color="default" className="port-process__pid">
            PID {proc.pid}
          </Tag>
          <Tooltip
            title={
              <div className="port-process__tip">
                <div>进程路径：{proc.path || "-"}</div>
                <div>命令行：{proc.command || "-"}</div>
              </div>
            }
          >
            <span className="port-process__name">{proc.name || "-"}</span>
          </Tooltip>
        </span>
      ))}
    </Space>
  );
}

/** 进程路径单元格（多进程逐行展示，过长时省略并可悬浮查看） */
function PathCell({ processes }: { processes?: PortProcess[] }) {
  const list = (processes ?? []).filter((proc) => proc.path);
  if (list.length === 0) {
    return <span className="port-process--unknown">-</span>;
  }
  return (
    <Space orientation="vertical" size={2}>
      {list.map((proc) => (
        <Tooltip key={`${proc.pid}-${proc.path}`} title={proc.path}>
          <span className="port-path">{proc.path}</span>
        </Tooltip>
      ))}
    </Space>
  );
}

export default function PortList() {
  const [rows, setRows] = useState<PortRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [unknown, setUnknown] = useState(0);
  const [loading, setLoading] = useState(true);
  const [protocol, setProtocol] = useState("");
  const [keyword, setKeyword] = useState("");
  const [error, setError] = useState("");

  const load = useCallback(
    async (nextProtocol = protocol, nextKeyword = keyword) => {
      setLoading(true);
      try {
        const res = await getHostPorts({
          protocol: nextProtocol || undefined,
          keyword: nextKeyword || undefined,
        });
        setRows(res.list ?? []);
        setTotal(res.total ?? 0);
        setUnknown(res.stats?.unknown ?? 0);
        setError("");
      } catch (e) {
        reportError(e, "加载主机监听端口");
        setError(e instanceof Error ? e.message : "加载主机监听端口失败");
        setRows([]);
        setTotal(0);
      } finally {
        setLoading(false);
      }
    },
    [protocol, keyword],
  );

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const columns: ColumnsType<PortRecord> = [
    {
      title: "端口",
      dataIndex: "port",
      width: 90,
      render: (value: number) => <strong>{value}</strong>,
    },
    {
      title: "协议",
      dataIndex: "protocol",
      width: 90,
      render: (value: string) => (
        <Tag color={protocolColor[value] || "default"}>
          {(value || "-").toUpperCase()}
        </Tag>
      ),
    },
    {
      title: "监听地址",
      dataIndex: "address",
      width: 180,
      render: (value: string, record) => (
        <Tooltip
          title={
            record.family === "ipv6"
              ? `IPv6 地址，:: 表示全部地址`
              : value === "0.0.0.0"
                ? "监听全部网卡"
                : "监听指定地址"
          }
        >
          <span className="port-address">
            {value}:{record.port}
          </span>
        </Tooltip>
      ),
    },
    {
      title: "进程号 / 进程名",
      dataIndex: "processes",
      width: 190,
      render: (_: unknown, record) => (
        <ProcessCell processes={record.processes} />
      ),
    },
    {
      title: "进程路径",
      dataIndex: "processes",
      render: (_: unknown, record) => <PathCell processes={record.processes} />,
    },
  ];

  const extra = (
    <Space size={8} wrap>
      {unknown > 0 ? (
        <Tooltip title="通常是被其它用户或容器持有的进程，当前权限无法读取其信息">
          <span className="host-metric__extra">未关联进程 {unknown} 项</span>
        </Tooltip>
      ) : null}
      <Select
        value={protocol}
        style={{ width: 120 }}
        options={PROTOCOL_OPTIONS}
        onChange={(value) => {
          setProtocol(value);
          load(value, keyword);
        }}
      />
      <Input.Search
        placeholder="端口 / 进程名 / 路径"
        style={{ width: 220 }}
        allowClear
        value={keyword}
        onChange={(e) => setKeyword(e.target.value)}
        onSearch={(value) => load(protocol, value)}
      />
    </Space>
  );

  return (
    <Card
      title="监听端口"
      size="small"
      extra={extra}
      styles={{ body: { paddingTop: 0 } }}
    >
      {error ? (
        <Empty description={error} image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        <Table<PortRecord>
          rowKey={(record) =>
            `${record.protocol}-${record.address}-${record.port}`
          }
          size="small"
          loading={loading}
          columns={columns}
          dataSource={rows}
          pagination={
            total > 10
              ? { pageSize: 10, size: "small", showSizeChanger: false }
              : false
          }
          scroll={{ x: 720 }}
          locale={{
            emptyText: (
              <Empty
                description={
                  total === 0 && (protocol || keyword)
                    ? "没有匹配的监听端口"
                    : "未采集到监听端口"
                }
                image={Empty.PRESENTED_IMAGE_SIMPLE}
              />
            ),
          }}
        />
      )}
    </Card>
  );
}
