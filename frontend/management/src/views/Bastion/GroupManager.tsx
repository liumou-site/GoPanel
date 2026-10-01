/**
 * 堡垒机分组管理弹窗
 *
 * 分组为独立实体：支持新建空分组、重命名（级联更新组内主机）、
 * 删除（组内主机保留且分组清空）。展示每个分组的主机数。
 */
import { useEffect, useState } from "react";
import {
  Button,
  Input,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  message,
} from "antd";
import { DeleteOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import type { BastionGroup } from "@/types/bastion/response";
import "./bastion.css";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  groups: BastionGroup[]; /** 分组列表（必填） */
  loading: boolean; /** 加载中状态（必填） */
  onCancel: () => void; /** 取消/关闭回调（必填） */
  onCreate: (name: string) => Promise<void>; /** 创建新分组回调（必填） */
  onRename: (
    id: number,
    oldName: string,
    newName: string,
  ) => Promise<void>; /** 重命名分组回调（必填） */
  onDelete: (
    id: number,
    name: string,
  ) => Promise<void>; /** 删除分组回调（必填） */
}

export default function GroupManager({
  open,
  groups,
  loading,
  onCancel,
  onCreate,
  onRename,
  onDelete,
}: Props) {
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [creating, setCreating] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [editing, setEditing] = useState(false);

  useEffect(() => {
    if (!open) return;
    setCreateOpen(false);
    setEditId(null);
    setEditName("");
    setName("");
  }, [open]);

  const handleCreate = async () => {
    const value = name.trim();
    if (!value) {
      message.warning("请输入分组名称");
      return;
    }
    setCreating(true);
    try {
      await onCreate(value);
      setCreateOpen(false);
      setName("");
    } catch {
      // 错误提示由调用方弹出
    } finally {
      setCreating(false);
    }
  };

  const handleRename = async () => {
    if (editId === null) return;
    const value = editName.trim();
    if (!value) {
      message.warning("请输入分组名称");
      return;
    }
    setEditing(true);
    try {
      const oldName = groups.find((g) => g.id === editId)?.name ?? "";
      await onRename(editId, oldName, value);
      setEditId(null);
      setEditName("");
    } catch {
      // 错误提示由调用方弹出
    } finally {
      setEditing(false);
    }
  };

  const columns = [
    {
      title: "分组名称",
      dataIndex: "name",
      key: "name",
      render: (v: string) => <Tag color="blue">{v}</Tag>,
    },
    {
      title: "主机数",
      dataIndex: "count",
      key: "count",
      width: 100,
    },
    {
      title: "操作",
      key: "actions",
      width: 150,
      render: (_: unknown, record: BastionGroup) => (
        <Space size="small">
          <Button
            type="text"
            size="small"
            icon={<EditOutlined />}
            onClick={() => {
              setEditId(record.id);
              setEditName(record.name);
            }}
          >
            重命名
          </Button>
          <Popconfirm
            title="删除分组"
            description={
              record.count > 0
                ? `组内 ${record.count} 台主机将保留并清空分组，确认删除？`
                : "确认删除该分组？"
            }
            okText="删除"
            cancelText="取消"
            okButtonProps={{ danger: true }}
            onConfirm={() => onDelete(record.id, record.name)}
          >
            <Button type="text" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Modal
      title="分组管理"
      open={open}
      onCancel={onCancel}
      footer={null}
      width={560}
      destroyOnClose
    >
      {!createOpen && editId === null ? (
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreateOpen(true)}
          style={{ marginBottom: 12 }}
        >
          新建分组
        </Button>
      ) : null}

      {createOpen ? (
        <Space.Compact style={{ width: "100%", marginBottom: 12 }}>
          <Input
            placeholder="分组名称，如：生产环境"
            value={name}
            onChange={(e) => setName(e.target.value)}
            onPressEnter={handleCreate}
            autoFocus
          />
          <Button type="primary" loading={creating} onClick={handleCreate}>
            创建
          </Button>
          <Button onClick={() => setCreateOpen(false)}>取消</Button>
        </Space.Compact>
      ) : null}

      {editId !== null ? (
        <Space.Compact style={{ width: "100%", marginBottom: 12 }}>
          <Input
            placeholder="新分组名称"
            value={editName}
            onChange={(e) => setEditName(e.target.value)}
            onPressEnter={handleRename}
            autoFocus
          />
          <Button type="primary" loading={editing} onClick={handleRename}>
            保存
          </Button>
          <Button
            onClick={() => {
              setEditId(null);
              setEditName("");
            }}
          >
            取消
          </Button>
        </Space.Compact>
      ) : null}

      <Table
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={groups}
        pagination={false}
      />
    </Modal>
  );
}
