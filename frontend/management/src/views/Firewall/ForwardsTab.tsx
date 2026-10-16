/** 端口转发标签页（socat 引擎）：状态提示 + 规则列表 + 新增/启停/删除 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  message,
} from "antd";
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
  operatePortForward,
} from "@/api/firewall";
import type { ForwardStatus, PortForward } from "@/types/firewall/response";
import { reportError } from "@/utils/error";
import ForwardFormModal from "./ForwardFormModal";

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
      await deletePortForward(r.id);
      message.success("转发规则已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除转发规则失败"));
    }
  };

  /** 启停：停用即让出源端口，存档保留 */
  const handleOperate = async (r: PortForward, checked: boolean) => {
    const action = checked ? "start" : "stop";
    try {
      await operatePortForward(r.id, action);
      message.success(checked ? "转发规则已启动" : "转发规则已停止");
      load();
    } catch (err) {
      message.error(reportError(err, checked ? "启动失败" : "停止失败"));
    }
  };

  const columns: ColumnsType<PortForward> = [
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
          onChange={(checked) => void handleOperate(r, checked)}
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
          onConfirm={() => handleDelete(r)}
        >
          <Button type="link" danger size="small" icon={<DeleteOutlined />}>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  // 异常规则给出可读原因（源端口被占 / socat 缺失等）
  const errorRows = rows.filter((r) => r.status === "error");

  return (
    <div>
      {fstatus && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type={fstatus.available ? "info" : "error"}
          message={
            fstatus.available
              ? `转发引擎：${fstatus.engine}　重启恢复：${
                  fstatus.systemd_present
                    ? "systemd unit（机器重启自动恢复）"
                    : "面板托管（面板重启时重拉）"
                }`
              : "未检测到 socat"
          }
          description={
            fstatus.available
              ? `${fstatus.message}${errorRows.length > 0 ? `；${errorRows.length} 条规则启动异常` : ""}`
              : fstatus.message
          }
          style={{ marginBottom: 12 }}
        />
      )}
      {errorRows.length > 0 && (
        <Alert
          className="fw-fwd-alert"
          showIcon
          type="warning"
          message="部分转发规则启动异常"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {errorRows.slice(0, 5).map((r) => (
                <li key={r.id}>
                  {r.protocol.toUpperCase()} {r.src_port} → {r.dst_ip}:
                  {r.dst_port}：{r.last_error}
                </li>
              ))}
            </ul>
          }
          style={{ marginBottom: 12 }}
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
        scroll={{ x: 1080 }}
        locale={{
          emptyText: "暂无转发规则，点击「新增转发」添加",
        }}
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
