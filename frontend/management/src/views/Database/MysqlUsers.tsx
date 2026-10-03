/** MySQL 账号管理：列表 + 创建/改密/改主机/删除 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Table,
  message,
} from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  changeMysqlUserPassword,
  createMysqlUser,
  deleteMysqlUser,
  listMysqlUsers,
  updateMysqlUser,
} from "@/api/database_mysql";
import type { MysqlUserView } from "@/types/database/response_engines";

export default function MysqlUsers({ instance }: { instance: string }) {
  const [rows, setRows] = useState<MysqlUserView[]>([]);
  const [loading, setLoading] = useState(false);
  const [mode, setMode] = useState<"create" | "password" | "edit" | null>(null);
  const [target, setTarget] = useState<MysqlUserView | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  // 弹窗关闭即卸载表单：此后的残余写值丢弃
  const aliveRef = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await listMysqlUsers(instance));
    } catch (err) {
      message.error(reportError(err, "加载账号失败"));
    } finally {
      setLoading(false);
    }
  }, [instance]);

  useEffect(() => {
    load();
  }, [load]);

  const openModal = (
    m: "create" | "password" | "edit",
    row?: MysqlUserView,
  ) => {
    setTarget(row ?? null);
    setMode(m);
    form.resetFields();
    aliveRef.current = true;
    if (m === "create") {
      form.setFieldsValue({ database: instance, host: "%" });
    } else if (row) {
      form.setFieldsValue({
        database: instance,
        username: row.username,
        host: row.host,
      });
    }
  };

  const closeModal = () => {
    aliveRef.current = false;
    setMode(null);
  };

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      if (mode === "create") {
        await createMysqlUser(v);
      } else if (mode === "password") {
        await changeMysqlUserPassword({
          database: instance,
          username: target!.username,
          host: target!.host,
          password: v.password,
        });
      } else if (target) {
        await updateMysqlUser({
          database: instance,
          username: target.username,
          host: target.host,
          new_host: v.new_host || target.host,
          description: v.description,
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

  const del = async (r: MysqlUserView) => {
    try {
      await deleteMysqlUser({
        database: instance,
        username: r.username,
        host: r.host,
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
    { title: "主机", dataIndex: "host", width: 140 },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 230,
      render: (_: unknown, r: MysqlUserView) => (
        <Space>
          <Button size="small" onClick={() => openModal("password", r)}>
            改密
          </Button>
          <Button size="small" onClick={() => openModal("edit", r)}>
            编辑
          </Button>
          <Popconfirm
            title={`确认删除账号 ${r.username}@${r.host}？`}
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

  const modalTitle =
    mode === "create"
      ? `新建账号 - ${instance}`
      : mode === "password"
        ? `修改密码 - ${target?.username}@${target?.host}`
        : `编辑账号 - ${target?.username}@${target?.host}`;

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => openModal("create")}
        >
          新建账号
        </Button>
      </Space>
      <Table
        rowKey={(r) => `${r.username}@${r.host}`}
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        scroll={{ x: "max-content" }}
      />
      <Modal
        title={modalTitle}
        open={mode !== null}
        onCancel={closeModal}
        onOk={submit}
        confirmLoading={saving}
        width={480}
        forceRender={false}
      >
        <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item name="database" hidden>
            <Input />
          </Form.Item>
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
              <Form.Item name="host" label="可访问主机">
                <Input placeholder="% / localhost / IP" />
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
          {mode === "edit" && (
            <>
              <Form.Item name="new_host" label="新主机（留空不变）">
                <Input placeholder={target?.host} />
              </Form.Item>
              <Form.Item
                name="description"
                label="描述"
                initialValue={target?.description}
              >
                <Input />
              </Form.Item>
            </>
          )}
        </Form>
      </Modal>
    </div>
  );
}
