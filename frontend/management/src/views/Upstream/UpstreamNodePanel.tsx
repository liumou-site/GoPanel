/**
 * 后端节点资源管理面板：全局基础资产列表（表格 + 新增/编辑/删除/检测）。
 * 节点独立于上游存在，可被多个上游绑定复用；权重不在节点上配置，
 * 由上游的绑定关系决定（见 UpstreamForm）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Tooltip,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ApiOutlined,
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  addUpstreamNode,
  checkUpstreamNode,
  deleteUpstreamNode,
  editUpstreamNode,
  getUpstreamNodeList,
} from "@/api/upstream";
import type { UpstreamNodeItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import { renderOnline, renderStatus } from "./upstreamStatus";

/** 节点新增/编辑表单值 */
interface NodeFormValue {
  name: string;
  address: string;
  port: number;
  status: string;
  remark?: string;
}

const emptyNodeForm: NodeFormValue = {
  name: "",
  address: "",
  port: 80,
  status: "enabled",
  remark: "",
};

export default function UpstreamNodePanel() {
  const [data, setData] = useState<UpstreamNodeItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<UpstreamNodeItem | null>(null);
  const [checkingId, setCheckingId] = useState<number | null>(null);
  const [form] = Form.useForm<NodeFormValue>();

  const load = useCallback(
    async (p = page, ps = pageSize, kw = keyword) => {
      setLoading(true);
      try {
        const res = await getUpstreamNodeList({
          page: p,
          size: ps,
          like_name: kw || undefined,
          address: kw || undefined,
        });
        setData(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载后端节点失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, keyword],
  );

  useEffect(() => {
    load(1, pageSize, "");
    // 仅首屏加载一次，后续分页/搜索由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = () => {
    setPage(1);
    load(1, pageSize, keyword);
  };

  const openAdd = () => {
    setEditing(null);
    form.setFieldsValue(emptyNodeForm);
    setFormOpen(true);
  };

  const openEdit = (record: UpstreamNodeItem) => {
    setEditing(record);
    form.setFieldsValue({
      name: record.name,
      address: record.address,
      port: record.port,
      status: record.status || "enabled",
      remark: record.remark || "",
    });
    setFormOpen(true);
  };

  const handleSubmit = async () => {
    const values = await form.validateFields();
    try {
      if (editing?.id) {
        await editUpstreamNode(editing.id, values);
        message.success("编辑成功");
      } else {
        await addUpstreamNode(values);
        message.success("新增成功");
      }
      setFormOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  const handleDelete = async (record: UpstreamNodeItem) => {
    try {
      await deleteUpstreamNode(record.id);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败（被上游绑定时需先解除绑定）"));
    }
  };

  const handleCheck = async (record: UpstreamNodeItem) => {
    setCheckingId(record.id);
    try {
      const result = await checkUpstreamNode(record.id);
      if (result.online === "on") {
        message.success(`${record.name}：在线（${result.latency}ms）`);
      } else if (result.online === "off") {
        message.warning(`${record.name}：离线${result.error ? `（${result.error}）` : ""}`);
      } else {
        message.info(`${record.name}：未探测${result.error ? `（${result.error}）` : ""}`);
      }
      load();
    } catch (err) {
      message.error(reportError(err, "检测失败"));
    } finally {
      setCheckingId(null);
    }
  };

  const columns: ColumnsType<UpstreamNodeItem> = [
    { title: "ID", dataIndex: "id", width: 70 },
    { title: "名称", dataIndex: "name", width: 160 },
    {
      title: "地址",
      width: 220,
      render: (_, r) => (
        <code>
          {r.address}:{r.port}
        </code>
      ),
    },
    {
      title: "在线状态",
      dataIndex: "online",
      width: 100,
      render: renderOnline,
    },
    { title: "状态", dataIndex: "status", width: 80, render: renderStatus },
    {
      title: "来源应用",
      dataIndex: "app_ident",
      width: 150,
      render: (v) =>
        v ? (
          <Tooltip title="商店应用安装时自动创建">
            <Tag color="blue">{v}</Tag>
          </Tooltip>
        ) : (
          <Tag>手工</Tag>
        ),
    },
    { title: "备注", dataIndex: "remark", ellipsis: true },
    {
      title: "操作",
      width: 210,
      render: (_, record) => (
        <Space size={4}>
          <Button
            type="link"
            size="small"
            icon={<ApiOutlined />}
            loading={checkingId === record.id}
            onClick={() => handleCheck(record)}
          >
            检测
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="确定删除该节点吗？（被上游绑定时将拒绝删除）"
            onConfirm={() => handleDelete(record)}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <>
      <Card
        style={{ marginBottom: 16 }}
        styles={{ body: { padding: 12 } }}
      >
        <Space wrap>
          <Input
            allowClear
            placeholder="按名称/地址搜索"
            style={{ width: 220 }}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={search}
          />
          <Button type="primary" onClick={search}>
            搜索
          </Button>
          <Button
            icon={<ReloadOutlined />}
            onClick={() => {
              setKeyword("");
              setPage(1);
              load(1, pageSize, "");
            }}
          >
            重置
          </Button>
        </Space>
      </Card>
      <Card>
        <div style={{ marginBottom: 12 }}>
          <Button type="primary" icon={<PlusOutlined />} onClick={openAdd}>
            新增节点
          </Button>
        </div>
        <Table<UpstreamNodeItem>
          rowKey="id"
          loading={loading}
          columns={columns}
          dataSource={data}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: (p, ps) => {
              setPage(p);
              setPageSize(ps);
              load(p, ps);
            },
          }}
        />
      </Card>
      <Modal
        title={editing?.id ? "编辑后端节点" : "新增后端节点"}
        open={formOpen}
        onOk={handleSubmit}
        onCancel={() => setFormOpen(false)}
        destroyOnClose
      >
        <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
          <Form.Item
            label="节点名称"
            name="name"
            rules={[{ required: true, message: "请输入节点名称" }]}
          >
            <Input placeholder="如：app-web-8080" />
          </Form.Item>
          <Form.Item
            label="地址"
            name="address"
            rules={[{ required: true, message: "请输入节点地址" }]}
          >
            <Input placeholder="IP 或域名，如 127.0.0.1" />
          </Form.Item>
          <Form.Item
            label="端口"
            name="port"
            rules={[{ required: true, message: "请输入端口" }]}
          >
            <InputNumber min={1} max={65535} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label="状态" name="status">
            <Select
              options={[
                { value: "enabled", label: "启用" },
                { value: "disabled", label: "禁用" },
              ]}
            />
          </Form.Item>
          <Form.Item label="备注" name="remark">
            <Input.TextArea rows={2} placeholder="可选备注" />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
