/** 快捷命令侧栏：内置只读预设 + 自定义命令 CRUD，点击即注入当前终端 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Drawer,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Tag,
  Tooltip,
  message,
} from "antd";
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  SendOutlined,
} from "@ant-design/icons";
import {
  createQuickCommand,
  deleteQuickCommand,
  listQuickCommands,
  updateQuickCommand,
} from "@/api/database";
import type { DatabaseType } from "@/types/database/response";
import type { DBQuickCommandView } from "@/types/database/response";
import { reportError } from "@/utils/error";
import { normalizeDBType } from "./terminalCommands";

interface Props {
  open: boolean;
  onClose: () => void;
  dbType: string;
  onInject: (text: string) => void;
}

interface FormValues {
  name: string;
  command: string;
}

export default function QuickCommandPanel({
  open,
  onClose,
  dbType,
  onInject,
}: Props) {
  const [rows, setRows] = useState<DBQuickCommandView[]>([]);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<DBQuickCommandView | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<FormValues>();
  const type = normalizeDBType(dbType);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await listQuickCommands(type));
    } catch (err) {
      message.error(reportError(err, "加载快捷命令失败"));
    } finally {
      setLoading(false);
    }
  }, [type]);

  useEffect(() => {
    if (open) load();
  }, [open, load]);

  const inject = (cmd: DBQuickCommandView) => {
    onInject(cmd.command.endsWith("\r") ? cmd.command : `${cmd.command}\r`);
    message.success(`已注入「${cmd.name}」`);
  };

  const openCreate = () => {
    setEditing(null);
    form.setFieldsValue({ name: "", command: "" });
    setModalOpen(true);
  };

  const openEdit = (row: DBQuickCommandView) => {
    setEditing(row);
    form.setFieldsValue({ name: row.name, command: row.command });
    setModalOpen(true);
  };

  const save = async () => {
    let values: FormValues;
    try {
      values = await form.validateFields();
    } catch {
      return; // 表单校验失败由 antd 就地提示，不要弹「保存失败」
    }
    setSaving(true);
    try {
      const payload = {
        name: values.name.trim(),
        command: values.command.trim(),
        db_type: type as DatabaseType,
      };
      if (editing) {
        await updateQuickCommand(editing.uuid, payload);
      } else {
        await createQuickCommand(payload);
      }
      message.success(editing ? "已更新命令" : "已新增命令");
      setModalOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "保存快捷命令失败"));
    } finally {
      setSaving(false);
    }
  };

  const remove = async (row: DBQuickCommandView) => {
    try {
      await deleteQuickCommand(row.uuid);
      message.success("已删除命令");
      load();
    } catch (err) {
      message.error(reportError(err, "删除快捷命令失败"));
    }
  };

  const builtin = rows.filter((r) => r.builtin);
  const custom = rows.filter((r) => !r.builtin);

  // 抽屉跟随主题（玻璃面），行卡与文字一律走设计系统变量，不写死暗色值
  const renderRow = (row: DBQuickCommandView) => (
    <div
      key={row.uuid}
      style={{
        display: "flex",
        alignItems: "center",
        gap: 8,
        padding: "9px 10px",
        marginBottom: 6,
        borderRadius: 8,
        border: "1px solid var(--glass-border)",
        background: "var(--glass-bg)",
      }}
    >
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ fontSize: 13, color: "var(--text-1)" }}>{row.name}</div>
        <div
          style={{
            fontFamily: "Menlo, Consolas, monospace",
            fontSize: 11,
            color: "var(--text-3)",
            overflow: "hidden",
            textOverflow: "ellipsis",
            whiteSpace: "nowrap",
          }}
        >
          {row.command}
        </div>
      </div>
      <Tooltip title="注入终端执行">
        <Button
          size="small"
          type="primary"
          icon={<SendOutlined />}
          onClick={() => inject(row)}
        />
      </Tooltip>
      {!row.builtin && (
        <>
          <Button
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEdit(row)}
          />
          <Popconfirm
            title="删除该命令？"
            onConfirm={() => remove(row)}
            okText="删除"
            cancelText="取消"
          >
            <Button size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </>
      )}
    </div>
  );

  return (
    <>
      <Drawer
        title={
          <Space>
            <span>快捷命令</span>
            <Tag color="blue">{type}</Tag>
          </Space>
        }
        width={380}
        open={open}
        onClose={onClose}
        extra={
          <Button size="small" icon={<PlusOutlined />} onClick={openCreate}>
            新增
          </Button>
        }
      >
        <div style={{ marginBottom: 12, fontSize: 12, color: "var(--text-3)" }}>
          点击「发送」把命令注入当前终端并执行；自定义命令会按实例类型分组保存。
        </div>
        {loading ? (
          <div style={{ color: "var(--text-3)" }}>加载中…</div>
        ) : rows.length === 0 ? (
          <Empty description="暂无可用命令" />
        ) : (
          <>
            <div
              style={{ margin: "8px 0", fontSize: 12, color: "var(--accent)" }}
            >
              内置预设
            </div>
            {builtin.map(renderRow)}
            <div
              style={{
                margin: "16px 0 8px",
                fontSize: 12,
                color: "var(--accent-2)",
              }}
            >
              自定义命令
            </div>
            {custom.length ? (
              custom.map(renderRow)
            ) : (
              <div style={{ fontSize: 12, color: "var(--text-3)" }}>
                还没有自定义命令，点右上角「新增」创建。
              </div>
            )}
          </>
        )}
      </Drawer>

      <Modal
        title={editing ? "编辑快捷命令" : "新增快捷命令"}
        open={modalOpen}
        onOk={save}
        confirmLoading={saving}
        onCancel={() => setModalOpen(false)}
        okText="保存"
        cancelText="取消"
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="name"
            label="显示名称"
            rules={[{ required: true, message: "请输入显示名称" }]}
          >
            <Input placeholder="例如：查看慢查询" />
          </Form.Item>
          <Form.Item
            name="command"
            label="命令文本"
            rules={[{ required: true, message: "请输入命令文本" }]}
            extra="点击时自动追加回车，不需要在结尾写分号之外的换行"
          >
            <Input.TextArea
              rows={3}
              placeholder="SHOW VARIABLES LIKE 'slow_query_log';"
            />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
