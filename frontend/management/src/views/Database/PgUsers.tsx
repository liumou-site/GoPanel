/** PostgreSQL 用户管理：列表 + 创建/改密/超级用户/删除 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Checkbox,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  message,
} from "antd";
import { PlusOutlined, ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import {
  changePgPrivileges,
  changePgUserPassword,
  createPgUser,
  deletePgUser,
  listPgUsers,
} from "@/api/database_nosql";
import { syncDatabaseUsers } from "@/api/database";
import type { PostgresqlUserView } from "@/types/database/response_engines";

export default function PgUsers({
  instance,
  refreshKey = 0,
}: {
  instance: string;
  /** 外部数据变化（如建库同时建用户）时递增，触发用户列表重新加载 */
  refreshKey?: number;
}) {
  const [rows, setRows] = useState<PostgresqlUserView[]>([]);
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [mode, setMode] = useState<"create" | "password" | null>(null);
  const [target, setTarget] = useState<PostgresqlUserView | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  // 弹窗关闭即卸载表单：此后的残余写值丢弃
  const aliveRef = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await listPgUsers(instance));
    } catch (err) {
      message.error(reportError(err, "加载用户失败"));
    } finally {
      setLoading(false);
    }
  }, [instance]);

  useEffect(() => {
    load();
  }, [load, refreshKey]);

  const sync = async () => {
    setSyncing(true);
    try {
      await syncDatabaseUsers("postgresql", instance);
      message.success("同步完成");
      load();
    } catch (err) {
      message.error(reportError(err, "同步失败"));
    } finally {
      setSyncing(false);
    }
  };

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      if (mode === "create") {
        await createPgUser({ ...v, instance_uuid: instance });
      } else if (target) {
        await changePgUserPassword({
          user_uuid: target.uuid,
          password: v.password,
        });
      }
      message.success("操作成功");
      closeModal();
      load();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "操作失败"));
    } finally {
      setSaving(false);
    }
  };

  const closeModal = () => {
    aliveRef.current = false;
    setMode(null);
  };

  const toggleSuper = async (r: PostgresqlUserView, superUser: boolean) => {
    try {
      await changePgPrivileges({
        instance_uuid: instance,
        user_uuid: r.uuid,
        super_user: superUser,
        description: r.description,
      });
      message.success("权限已更新");
      load();
    } catch (err) {
      message.error(reportError(err, "变更权限失败"));
    }
  };

  const del = async (r: PostgresqlUserView) => {
    try {
      await deletePgUser({
        user_uuid: r.uuid,
      });
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns = [
    {
      title: "用户名",
      dataIndex: "username",
      render: (v: string) => <b>{v}</b>,
    },
    {
      title: "超级用户",
      dataIndex: "super_user",
      width: 140,
      render: (v: boolean, r: PostgresqlUserView) => (
        <Checkbox
          checked={v}
          onChange={(e) => toggleSuper(r, e.target.checked)}
        >
          {v ? <Tag color="gold">SUPERUSER</Tag> : "普通用户"}
        </Checkbox>
      ),
    },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 160,
      render: (_: unknown, r: PostgresqlUserView) => (
        <Space>
          <Button
            size="small"
            onClick={() => {
              setTarget(r);
              setMode("password");
              aliveRef.current = true;
              form.resetFields();
            }}
          >
            改密
          </Button>
          <Popconfirm
            title={`确认删除用户 ${r.username}？`}
            onConfirm={() => del(r)}
          >
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Button icon={<SyncOutlined />} loading={syncing} onClick={sync}>
          同步实例内用户
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => {
            setTarget(null);
            setMode("create");
            aliveRef.current = true;
            form.resetFields();
          }}
        >
          新建用户
        </Button>
      </Space>
      <Table
        rowKey="uuid"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        scroll={{ x: "max-content" }}
      />
      <Modal
        title={
          mode === "create" ? "新建用户" : `修改密码 - ${target?.username}`
        }
        open={mode !== null}
        onCancel={closeModal}
        onOk={submit}
        confirmLoading={saving}
        width={460}
        forceRender={false}
      >
        <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
          {mode === "create" && (
            <>
              <Form.Item
                name="username"
                label="用户名"
                rules={[{ required: true, message: "请输入用户名" }]}
              >
                <Input />
              </Form.Item>
              <Form.Item
                name="password"
                label="密码"
                rules={[{ required: true, message: "请输入密码" }]}
              >
                <PasswordField />
              </Form.Item>
              <Form.Item name="super_user" valuePropName="checked">
                <Checkbox>超级用户</Checkbox>
              </Form.Item>
              <Form.Item name="description" label="描述">
                <Input />
              </Form.Item>
            </>
          )}
          {mode === "password" && (
            <Form.Item
              name="password"
              label="新密码"
              rules={[{ required: true, message: "请输入新密码" }]}
            >
              <PasswordField />
            </Form.Item>
          )}
        </Form>
      </Modal>
    </div>
  );
}
