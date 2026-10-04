/**
 * 后端节点资源管理面板：全局基础资产列表（表格 + 新增/编辑/删除/检测）。
 * 节点独立于上游存在，可被多个上游绑定复用；权重不在节点上配置，
 * 由上游的绑定关系决定（见 UpstreamForm）。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Form, Input, Space, Table, message } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  addUpstreamNode,
  checkUpstreamNode,
  deleteUpstreamNode,
  editUpstreamNode,
  getUpstreamNodeList,
} from "@/api/upstream";
import type { UpstreamNodeItem } from "@/types/manager/network/response";
import { reportError } from "@/utils/error";
import { UpstreamNodeColumns } from "./UpstreamNodeColumns";
import UpstreamNodeFormModal from "./UpstreamNodeFormModal";
import { emptyNodeForm } from "./upstreamNodeForm";
import type { NodeFormValue } from "./upstreamNodeForm";

export default function UpstreamNodePanel() {
  const [data, setData] = useState<UpstreamNodeItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<UpstreamNodeItem | null>(null);
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);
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
      if (editing?.uuid) {
        await editUpstreamNode(editing.uuid, values);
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
      await deleteUpstreamNode(record.uuid);
      message.success("删除成功");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败（被上游绑定时需先解除绑定）"));
    }
  };

  const handleCheck = async (record: UpstreamNodeItem) => {
    setCheckingUuid(record.uuid);
    try {
      const result = await checkUpstreamNode(record.uuid);
      if (result.online === "on") {
        message.success(`${record.name}：在线（${result.latency}ms）`);
      } else if (result.online === "off") {
        message.warning(
          `${record.name}：离线${result.error ? `（${result.error}）` : ""}`,
        );
      } else {
        message.info(
          `${record.name}：未探测${result.error ? `（${result.error}）` : ""}`,
        );
      }
      load();
    } catch (err) {
      message.error(reportError(err, "检测失败"));
    } finally {
      setCheckingUuid(null);
    }
  };

  const columns = UpstreamNodeColumns({
    checkingUuid,
    onCheck: handleCheck,
    onEdit: openEdit,
    onDelete: handleDelete,
  });

  return (
    <>
      <Card style={{ marginBottom: 16 }} styles={{ body: { padding: 12 } }}>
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
          rowKey="uuid"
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
      <UpstreamNodeFormModal
        open={formOpen}
        editing={editing}
        form={form}
        onSubmit={handleSubmit}
        onCancel={() => setFormOpen(false)}
      />
    </>
  );
}
