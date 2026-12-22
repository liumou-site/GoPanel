/** PostgreSQL 数据库列表：分页 + 建库（可选建用户）/ 删库 / 同步 */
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
  Select,
  Space,
  Table,
  message,
} from "antd";
import { PlusOutlined, ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import { createPgDB, deletePgDB, listPgDBs } from "@/api/database_nosql";
import { syncDatabaseList } from "@/api/database";
import type { PostgresqlDBView } from "@/types/database/response_engines";
import BackupPanel from "./BackupPanel";

const ENCODINGS = ["UTF8", "UTF8MB4", "LATIN1", "SQL_ASCII"];

export default function PgDBs({
  instance,
  instanceName,
  onDataChanged,
}: {
  instance: string;
  instanceName: string;
  /** 建库（含同时建用户）成功后通知外层刷新用户列表 */
  onDataChanged?: () => void;
}) {
  const [rows, setRows] = useState<PostgresqlDBView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  // 弹窗关闭即卸载表单：此后的残余写值丢弃
  const aliveRef = useRef(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await listPgDBs({
        instance_uuid: instance,
        keyword,
        page,
        size,
      });
      setRows(data.items);
      setTotal(data.total);
    } catch (err) {
      message.error(reportError(err, "加载数据库列表失败"));
    } finally {
      setLoading(false);
    }
  }, [instance, keyword, page, size]);

  useEffect(() => {
    setKeyword("");
    setPage(1);
  }, [instance]);

  useEffect(() => {
    load();
  }, [load]);

  const closeModal = () => {
    aliveRef.current = false;
    setOpen(false);
  };

  const submit = async () => {
    try {
      const v = await form.validateFields();
      setSaving(true);
      await createPgDB({ ...v, instance_uuid: instance });
      message.success("建库成功");
      closeModal();
      load();
      onDataChanged?.();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "建库失败"));
    } finally {
      setSaving(false);
    }
  };

  const del = async (r: PostgresqlDBView) => {
    try {
      await deletePgDB({
        uuid: r.uuid,
        instance_uuid: instance,
        name: r.name,
        force_delete: true,
      });
      message.success("删除成功");
      if (rows.length === 1 && page > 1) setPage(page - 1);
      load();
    } catch (err) {
      message.error(reportError(err, "删库失败"));
    }
  };

  const columns = [
    { title: "库名", dataIndex: "name", render: (v: string) => <b>{v}</b> },
    { title: "编码", dataIndex: "format", width: 100 },
    { title: "绑定账号", dataIndex: "user_uuid", width: 150 },
    {
      title: "超级用户",
      dataIndex: "super_user",
      width: 100,
      render: (v: boolean) => (v ? "是" : "否"),
    },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 110,
      render: (_: unknown, r: PostgresqlDBView) => (
        <Popconfirm
          title={`确认删除数据库 ${r.name}？`}
          description="将同步删除实例上的库及面板记录"
          onConfirm={() => del(r)}
        >
          <Button size="small" danger>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <Space style={{ marginBottom: 12 }} wrap>
        <Input.Search
          allowClear
          placeholder="库名关键字"
          style={{ width: 240 }}
          onSearch={(v) => {
            setKeyword(v);
            setPage(1);
          }}
        />
        <Button
          icon={<SyncOutlined />}
          onClick={async () => {
            try {
              await syncDatabaseList("postgresql", instance);
              message.success("同步完成");
              load();
            } catch (err) {
              message.error(reportError(err, "同步失败"));
            }
          }}
        >
          同步实例内数据库
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <BackupPanel
          type="postgresql"
          uuid={instance}
          instanceName={instanceName}
        />
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => {
            form.resetFields();
            form.setFieldsValue({ format: "UTF8" });
            aliveRef.current = true;
            setOpen(true);
          }}
        >
          新建数据库
        </Button>
      </Space>
      <Table
        rowKey="uuid"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        scroll={{ x: "max-content" }}
        pagination={{
          current: page,
          pageSize: size,
          total,
          showSizeChanger: true,
          onChange: (p, s) => {
            setPage(p);
            setSize(s);
          },
        }}
      />
      <Modal
        title={`新建数据库 - ${instanceName}`}
        open={open}
        onCancel={closeModal}
        onOk={submit}
        confirmLoading={saving}
        width={520}
        forceRender={false}
      >
        <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item
            name="name"
            label="库名"
            rules={[{ required: true, message: "请输入库名" }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="format" label="编码">
            <Select
              options={ENCODINGS.map((e) => ({ value: e, label: e }))}
              allowClear
            />
          </Form.Item>
          <Form.Item name="username" label="同时创建用户（可选）">
            <Input placeholder="留空则仅建库" />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(a, b) => a.username !== b.username}>
            {({ getFieldValue }) =>
              getFieldValue("username") ? (
                <Space size={12} style={{ display: "flex" }}>
                  <Form.Item
                    name="password"
                    label="用户密码"
                    rules={[{ required: true, message: "请输入密码" }]}
                  >
                    <PasswordField />
                  </Form.Item>
                  <Form.Item name="super_user" valuePropName="checked">
                    <Checkbox>超级用户</Checkbox>
                  </Form.Item>
                </Space>
              ) : null
            }
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
