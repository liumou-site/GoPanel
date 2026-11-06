/** 宿主机数据库服务纳管面板：探测本机安装/运行的数据库服务，一键纳管为实例 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Badge,
  Button,
  Drawer,
  Form,
  Input,
  Modal,
  Space,
  Table,
  Tag,
  Tooltip,
  message,
} from "antd";
import { ClusterOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  adoptHostService,
  instanceServiceAction,
  listHostServices,
} from "@/api/database";
import type { HostServiceView } from "@/types/database/response";

const SERVICE_LABEL: Record<string, string> = {
  mysql: "MySQL",
  mariadb: "MariaDB",
  postgresql: "PostgreSQL",
  redis: "Redis",
  valkey: "Valkey",
  mongodb: "MongoDB",
};

export default function HostServicePanel({
  onAdopted,
}: {
  /** 纳管成功后回调（父页面刷新实例列表） */
  onAdopted?: () => void;
}) {
  const [rows, setRows] = useState<HostServiceView[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [adopting, setAdopting] = useState(false);
  const [acting, setActing] = useState<string | null>(null);
  const [adoptService, setAdoptService] = useState<HostServiceView | null>(
    null,
  );
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await listHostServices());
    } catch (err) {
      message.error(reportError(err, "探测宿主机数据库服务失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (open) load();
  }, [open, load]);

  const openAdopt = (row: HostServiceView) => {
    setAdoptService(row);
    form.setFieldsValue({
      name: row.service,
      port: row.port || undefined,
      username:
        row.db_type === "postgresql"
          ? "postgres"
          : row.db_type === "redis"
            ? "default"
            : "root",
      password: undefined,
      initial_db: undefined,
    });
  };

  const adopt = async () => {
    if (!adoptService) return;
    const values = await form.validateFields();
    setAdopting(true);
    try {
      await adoptHostService({
        service: adoptService.service,
        name: values.name,
        port: values.port,
        username: values.username,
        password: values.password,
        initial_db: values.initial_db,
      });
      message.success("纳管成功，已注册为数据库实例");
      setAdoptService(null);
      await load();
      onAdopted?.();
    } catch (err) {
      message.error(reportError(err, "纳管失败"));
    } finally {
      setAdopting(false);
    }
  };

  const runAction = async (
    row: HostServiceView,
    action: "restart" | "reload",
  ) => {
    if (!row.instance_uuid) return;
    setActing(row.service + action);
    try {
      await instanceServiceAction(row.instance_uuid, action);
      message.success(
        `${SERVICE_LABEL[row.service] ?? row.service} ${action} 完成`,
      );
      await load();
    } catch (err) {
      message.error(reportError(err, "服务操作失败"));
    } finally {
      setActing(null);
    }
  };

  const columns = [
    {
      title: "服务",
      width: 130,
      render: (_: unknown, r: HostServiceView) => (
        <b>{SERVICE_LABEL[r.service] ?? r.service}</b>
      ),
    },
    {
      title: "状态",
      width: 110,
      render: (_: unknown, r: HostServiceView) =>
        !r.installed ? (
          <Tag>未安装</Tag>
        ) : r.running ? (
          <Badge status="success" text="运行中" />
        ) : (
          <Badge status="warning" text="已停止" />
        ),
    },
    {
      title: "形态",
      dataIndex: "run_mode",
      width: 110,
      render: (v: string) =>
        v === "docker" ? (
          <Tag color="blue">容器</Tag>
        ) : (
          <Tag color="purple">宿主机</Tag>
        ),
    },
    {
      title: "版本",
      dataIndex: "version",
      width: 100,
      render: (v: string) => v || "-",
    },
    {
      title: "端口",
      width: 110,
      render: (_: unknown, r: HostServiceView) =>
        r.port ? (
          <span>
            {r.port}{" "}
            {r.listening && (
              <Tooltip title="本机端口监听中">
                <Tag color="green">监听</Tag>
              </Tooltip>
            )}
          </span>
        ) : (
          "-"
        ),
    },
    {
      title: "纳管状态",
      width: 120,
      render: (_: unknown, r: HostServiceView) =>
        r.adopted ? <Tag color="green">已纳管</Tag> : <Tag>未纳管</Tag>,
    },
    {
      title: "操作",
      width: 220,
      render: (_: unknown, r: HostServiceView) => (
        <Space>
          {r.installed && !r.adopted && (
            <Button
              size="small"
              type="primary"
              onClick={() => {
                openAdopt(r);
              }}
            >
              纳管
            </Button>
          )}
          {r.adopted && r.run_mode !== "docker" && r.instance_uuid && (
            <>
              <Button
                size="small"
                loading={acting === r.service + "restart"}
                onClick={() => runAction(r, "restart")}
              >
                重启
              </Button>
              <Button
                size="small"
                loading={acting === r.service + "reload"}
                onClick={() => runAction(r, "reload")}
              >
                重载
              </Button>
            </>
          )}
        </Space>
      ),
    },
  ];

  return (
    <>
      <Button icon={<ClusterOutlined />} onClick={() => setOpen(true)}>
        宿主机服务纳管
      </Button>
      <Drawer
        title="宿主机数据库服务"
        width={860}
        open={open}
        onClose={() => setOpen(false)}
        destroyOnHidden
      >
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="自动探测本机通过 systemd 直接安装或以容器运行的数据库服务"
          description="纳管后即可在「库与账号管理」中建库、建账号、授权与备份恢复；宿主机安装的服务还支持在此直接重启/重载。容器运行的数据库（如应用商店安装的 MySQL）注册为「本机容器」实例。"
        />
        <Space style={{ marginBottom: 12 }}>
          <Button icon={<ReloadOutlined />} loading={loading} onClick={load}>
            重新探测
          </Button>
        </Space>
        <Table
          rowKey="service"
          loading={loading}
          columns={columns}
          dataSource={rows}
          size="small"
          pagination={false}
        />
      </Drawer>
      <Modal
        title={`纳管 ${adoptService ? (SERVICE_LABEL[adoptService.service] ?? adoptService.service) : ""}`}
        open={!!adoptService}
        onOk={adopt}
        confirmLoading={adopting}
        onCancel={() => setAdoptService(null)}
        destroyOnHidden
        okText="连接并纳管"
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="name"
            label="实例名称"
            rules={[{ required: true, message: "请输入实例名称" }]}
          >
            <Input placeholder="默认与服务名一致" />
          </Form.Item>
          <Form.Item name="port" label="端口（空则自动探测）">
            <Input type="number" />
          </Form.Item>
          <Form.Item name="username" label="管理账号">
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label="管理密码"
            extra={
              adoptService &&
              (adoptService.db_type === "mysql" ||
                adoptService.db_type === "mariadb")
                ? "Debian/MariaDB 的 root 多为 unix_socket 免密：密码留空时自动改走本机 socket（如 /run/mysqld/mysqld.sock）；填了密码则走 TCP"
                : "本机免密部署（如未设密码的 Redis）可留空"
            }
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="initial_db" label="初始库（PostgreSQL）">
            <Input placeholder="postgres" />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
