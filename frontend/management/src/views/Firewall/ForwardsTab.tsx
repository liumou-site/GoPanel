/** 端口转发标签页：状态提示 + 转发规则列表 + 新增/删除 */
import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Popconfirm, Space, Table, Tag, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  DeleteOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  deletePortForward,
  getForwardStatus,
  getPortForwards,
} from "@/api/firewall";
import type { ForwardStatus, PortForward } from "@/types/firewall/response";
import { reportError } from "@/utils/error";
import ForwardFormModal from "./ForwardFormModal";

export default function ForwardsTab() {
  const [rows, setRows] = useState<PortForward[]>([]);
  const [fstatus, setFstatus] = useState<ForwardStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [s, l] = await Promise.all([getForwardStatus(), getPortForwards()]);
      setFstatus(s.status);
      setRows(l.list || []);
    } catch (err) {
      message.error(reportError(err, "加载端口转发失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const handleDelete = async (r: PortForward) => {
    try {
      await deletePortForward(r);
      message.success("转发规则已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除转发规则失败"));
    }
  };

  const columns: ColumnsType<PortForward> = [
    {
      title: "协议",
      dataIndex: "protocol",
      width: 80,
      render: (v: string) => <Tag>{v?.toUpperCase()}</Tag>,
    },
    { title: "源端口", dataIndex: "src_port", width: 90 },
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
      width: 100,
      render: (v?: string) => v || "全部",
    },
    {
      title: "备注",
      dataIndex: "remark",
      render: (v?: string) => v || "-",
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 90,
      render: (v: string) =>
        v === "active" ? (
          <Tag color="green">生效中</Tag>
        ) : (
          <Tag color="orange">未生效</Tag>
        ),
    },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, r) => (
        <Popconfirm
          title="确定删除该转发规则吗？"
          onConfirm={() => handleDelete(r)}
        >
          <Button type="link" danger size="small" icon={<DeleteOutlined />}>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      {fstatus && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type={fstatus.available ? "info" : "error"}
          message={
            fstatus.available
              ? `转发后端：${fstatus.backend}　内核转发：${
                  fstatus.ip_forward ? "已开启" : "未开启"
                }`
              : "未检测到 iptables / nftables"
          }
          description={fstatus.message}
        />
      )}
      <Space className="fw-fwd-toolbar">
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!fstatus?.available}
          onClick={() => setOpen(true)}
        >
          新增转发
        </Button>
      </Space>
      <Table<PortForward>
        rowKey={(r) => r.id}
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={false}
        scroll={{ x: 900 }}
        locale={{ emptyText: "暂无转发规则，点击「新增转发」添加" }}
      />
      <ForwardFormModal
        open={open}
        onCancel={() => setOpen(false)}
        onSuccess={() => {
          setOpen(false);
          load();
        }}
      />
    </div>
  );
}
