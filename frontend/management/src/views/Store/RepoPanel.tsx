/** 商店仓库源管理面板：只填地址即可接入任意商店仓库 */
import { useCallback, useEffect, useState } from "react";
import { Button, Form, Space, Table, message } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import {
  addStoreRepo,
  deleteStoreRepo,
  editStoreRepo,
  getStoreRepoList,
} from "@/api/store";
import type { StoreRepoFormData } from "@/types/store/request";
import type { StoreRepoItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import { RepoColumns } from "./RepoColumns";
import RepoFormModal from "./RepoFormModal";

export default function RepoPanel({
  refreshKey,
  onChanged,
  onSync,
}: {
  /** 外部刷新信号：同步任务完成后重载，展示最新的最后更新时间 */
  refreshKey: number;
  onChanged: () => void;
  /** 创建同步后台任务（由页面统一展示任务进度弹窗） */
  onSync: (id?: number) => Promise<void>;
}) {
  const [rows, setRows] = useState<StoreRepoItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [open, setOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<StoreRepoItem | null>(null);
  const [form] = Form.useForm<StoreRepoFormData>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getStoreRepoList({ page: 1, size: 100 });
      setRows(res.items || []);
    } catch (err) {
      message.error(reportError(err, "加载仓库源失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load, refreshKey]);

  const openForm = (record?: StoreRepoItem) => {
    setEditRecord(record || null);
    form.setFieldsValue(
      record
        ? {
            name: record.name,
            url: record.url,
            branch: record.branch,
            description: record.description,
            enabled: record.enabled,
            priority: record.priority,
          }
        : {
            name: "",
            url: "",
            branch: "main",
            description: "",
            enabled: "1",
            priority: 100,
          },
    );
    setOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    try {
      if (editRecord) {
        await editStoreRepo(editRecord.id, values);
        message.success("编辑成功");
      } else {
        await addStoreRepo(values);
        message.success("仓库已添加，正在拉取商店内容");
      }
      setOpen(false);
      load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "保存仓库失败"));
    }
  };

  const handleDelete = async (record: StoreRepoItem) => {
    try {
      await deleteStoreRepo(record.id);
      message.success("删除成功");
      load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除仓库失败"));
    }
  };

  /** 只负责创建任务，真正的同步在后台执行；弹窗由页面层统一展示 */
  const handleSync = async (record?: StoreRepoItem) => {
    setSyncing(true);
    try {
      await onSync(record?.id);
    } catch (err) {
      message.error(reportError(err, "创建同步任务失败"));
    } finally {
      setSyncing(false);
    }
  };

  return (
    <div>
      <Space style={{ marginBottom: 12 }}>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => openForm()}
        >
          添加仓库
        </Button>
        <Button
          icon={<ReloadOutlined />}
          loading={syncing}
          onClick={() => handleSync()}
        >
          同步全部
        </Button>
      </Space>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        columns={RepoColumns({
          syncing,
          onSync: handleSync,
          onEdit: openForm,
          onDelete: handleDelete,
        })}
        dataSource={rows}
        pagination={false}
      />
      <RepoFormModal
        open={open}
        isEdit={!!editRecord}
        form={form}
        onOk={submit}
        onCancel={() => setOpen(false)}
      />
    </div>
  );
}
