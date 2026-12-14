/** MongoDB 数据库列表：建库（绑定账号）/删库/绑定/改密/权限 */
import PasswordField from "@/components/PasswordField";
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Button,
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
import {
  createMongoDB,
  deleteMongoDB,
  listMongoDBs,
} from "@/api/database_nosql";
import { syncDatabaseList } from "@/api/database";
import type { MongodbDBView } from "@/types/database/response_engines";
import MongoUserOps, { type MongoUserOpsRef } from "./MongoUserOps";
import BackupPanel from "./BackupPanel";

const PERMISSIONS = ["dbOwner", "readWrite", "read", "userAdmin"];

export default function MongoDBs({
  instance,
  instanceName,
}: {
  instance: string;
  instanceName: string;
}) {
  const [rows, setRows] = useState<MongodbDBView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  // 弹窗关闭即卸载表单：此后的残余写值丢弃
  const aliveRef = useRef(false);
  // 弹窗句柄用 ref 持有：回调 ref 每次渲染传入新函数会导致句柄被反复重置
  const opsRef = useRef<MongoUserOpsRef | null>(null);
  // 用户操作弹窗的表单实例由页面创建并传入（规范：Form 弹窗不自建 form）
  const [opsForm] = Form.useForm();
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await listMongoDBs({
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
      await createMongoDB({ ...v, instance_uuid: instance });
      message.success("建库成功");
      closeModal();
      load();
    } catch (err) {
      if ((err as { errorFields?: unknown }).errorFields) return;
      message.error(reportError(err, "建库失败"));
    } finally {
      setSaving(false);
    }
  };

  const del = async (r: MongodbDBView) => {
    try {
      await deleteMongoDB({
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
    { title: "绑定账号", dataIndex: "user_uuid", width: 160 },
    { title: "描述", dataIndex: "description", ellipsis: true },
    {
      title: "操作",
      width: 320,
      render: (_: unknown, r: MongodbDBView) => (
        <Space>
          <Button size="small" onClick={() => opsRef.current?.open("bind", r)}>
            绑定账号
          </Button>
          <Button
            size="small"
            onClick={() => opsRef.current?.open("password", r)}
          >
            改密
          </Button>
          <Button
            size="small"
            onClick={() => opsRef.current?.open("privileges", r)}
          >
            权限
          </Button>
          <Popconfirm
            title={`确认删除数据库 ${r.name}？`}
            description="将同步删除实例上的库及面板记录"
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
              await syncDatabaseList("mongodb", instance);
              message.success("同步完成");
              load();
            } catch (err) {
              message.error(reportError(err, "同步失败"));
            }
          }}
        >
          同步
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load}>
          刷新
        </Button>
        <BackupPanel
          type="mongodb"
          uuid={instance}
          instanceName={instanceName}
        />
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => {
            form.resetFields();
            form.setFieldsValue({ permission: "dbOwner" });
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
        width={500}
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
          <Form.Item
            name="username"
            label="绑定账号"
            rules={[{ required: true, message: "请输入账号" }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label="账号密码"
            rules={[{ required: true, message: "请输入密码" }]}
          >
            <PasswordField />
          </Form.Item>
          <Form.Item name="permission" label="权限">
            <Select
              options={PERMISSIONS.map((p) => ({ value: p, label: p }))}
            />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>
      <MongoUserOps
        ref={opsRef}
        instance={instance}
        form={opsForm}
        onDone={load}
      />
    </div>
  );
}
