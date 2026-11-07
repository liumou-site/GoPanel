/** 备份/恢复面板：备份文件列表 + 新建备份 + 恢复 + 删除（各类型页复用） */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button, Input, Modal, Popconfirm, Space, Table, message } from "antd";
import {
  CloudUploadOutlined,
  PlusOutlined,
  ReloadOutlined,
  RollbackOutlined,
} from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import {
  createBackup,
  deleteBackup,
  listBackups,
  recoverDatabase,
} from "@/api/database";
import type { BackupFileView, DatabaseType } from "@/types/database/response";

export interface BackupPanelProps {
  type: DatabaseType;
  /** 实例 UUID（备份/恢复接口定位实例） */
  uuid: string;
  /** 实例名称（备份目录按实例名归档） */
  instanceName: string;
  /** 库名（MySQL/PG 建议传入；Redis/MongoDB 可空=整实例） */
  name?: string;
  trigger?: React.ReactNode;
}

function fmtSize(bytes: number): string {
  if (!bytes && bytes !== 0) return "-";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024)
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

export default function BackupPanel({
  type,
  uuid,
  instanceName,
  name,
  trigger,
}: BackupPanelProps) {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  const [rows, setRows] = useState<BackupFileView[]>([]);
  const [loading, setLoading] = useState(false);
  const [backing, setBacking] = useState(false);
  const [backName, setBackName] = useState(name ?? "");
  const [target, setTarget] = useState<BackupFileView | null>(null);
  // 弹窗关闭后放弃残余的异步回写（列表加载结果）
  const aliveRef = useRef(false);

  const load = useCallback(async () => {
    if (!aliveRef.current) return;
    setLoading(true);
    try {
      const rows = await listBackups(type, instanceName);
      if (aliveRef.current) setRows(rows);
    } catch (err) {
      message.error(reportError(err, "加载备份列表失败"));
    } finally {
      if (aliveRef.current) setLoading(false);
    }
  }, [type, instanceName]);

  const close = () => {
    aliveRef.current = false;
    setOpen(false);
  };

  useEffect(() => {
    if (open) load();
  }, [open, load]);

  const backup = async () => {
    setBacking(true);
    try {
      const r = await createBackup({
        instance_uuid: uuid,
        name: backName || undefined,
      });
      message.success(`备份完成：${r.file_name}`);
      load();
    } catch (err) {
      message.error(reportError(err, "备份失败"));
    } finally {
      setBacking(false);
    }
  };

  const recover = async () => {
    if (!target) return;
    try {
      await recoverDatabase({
        instance_uuid: uuid,
        name: backName || undefined,
        file_name: target.file_name,
      });
      message.success("恢复任务已提交，请关注实例状态");
      load();
    } catch (err) {
      message.error(reportError(err, "恢复失败"));
    }
  };

  const del = async (f: BackupFileView) => {
    try {
      await deleteBackup(type, instanceName, f.file_name);
      message.success("备份文件已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除备份失败"));
    }
  };

  const columns = [
    { title: "文件名", dataIndex: "file_name", ellipsis: true },
    { title: "大小", dataIndex: "size", width: 100, render: fmtSize },
    { title: "创建时间", dataIndex: "created_at", width: 160 },
    {
      title: "操作",
      width: 160,
      render: (_: unknown, r: BackupFileView) => (
        <Space>
          <Popconfirm
            title="确认从该备份恢复？"
            description="恢复会覆盖实例上对应数据，请谨慎操作"
            onConfirm={() => {
              setTarget(r);
              recover();
            }}
          >
            <Button
              size="small"
              type="primary"
              ghost
              icon={<RollbackOutlined />}
            >
              恢复
            </Button>
          </Popconfirm>
          <Popconfirm title="确认删除该备份文件？" onConfirm={() => del(r)}>
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <>
      <span
        onClick={() => {
          aliveRef.current = true;
          setOpen(true);
        }}
      >
        {trigger ?? <Button>备份恢复</Button>}
      </span>
      <Modal
        title={`备份与恢复 - ${instanceName}`}
        open={open}
        onCancel={close}
        footer={null}
        width={760}
        forceRender={false}
      >
        <Space style={{ marginBottom: 12 }} wrap>
          <Input
            placeholder="库名（可选，留空=整实例）"
            style={{ width: 240 }}
            value={backName}
            onChange={(e) => setBackName(e.target.value)}
          />
          <Button
            type="primary"
            icon={<PlusOutlined />}
            loading={backing}
            onClick={backup}
          >
            新建备份
          </Button>
          <Button icon={<ReloadOutlined />} onClick={load}>
            刷新
          </Button>
          <Button
            icon={<CloudUploadOutlined />}
            onClick={() =>
              navigate(
                `/manager/backup?tab=records&target_type=database&keyword=${encodeURIComponent(instanceName)}`,
              )
            }
          >
            备份中心记录
          </Button>
          {type === "redis" && (
            <span style={{ color: "var(--text-3)", fontSize: 12 }}>
              Redis 备份/恢复仅支持本机容器实例
            </span>
          )}
        </Space>
        <Table
          rowKey="file_name"
          loading={loading}
          columns={columns}
          dataSource={rows}
          size="small"
          scroll={{ x: "max-content" }}
          // 备份文件随实例使用持续增长：列表分页展示，避免弹窗里出现超长滚动
          pagination={{
            pageSize: 20,
            showSizeChanger: true,
            showTotal: (t) => `共 ${t} 条`,
          }}
          locale={{ emptyText: "暂无备份文件" }}
        />
      </Modal>
    </>
  );
}
