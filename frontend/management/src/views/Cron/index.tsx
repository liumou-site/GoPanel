/**
 * 系统定时任务管理页（仅宿主机安装的面板可用）
 *
 * 管理范围：用户 crontab（/var/spool/cron*）、/etc/crontab、/etc/cron.d/*。
 * 支持新增、编辑、启用/禁用（行首注释）与删除；容器部署时显示不可用提示。
 */
import { useCallback, useEffect, useState } from "react";
import PageTitle from "@/components/PageTitle";
import {
  Alert,
  Button,
  Card,
  Empty,
  Form,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import JobFormModal, { type JobFormValues } from "./JobFormModal";
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  createCronJob,
  deleteCronJob,
  getCronList,
  toggleCronJob,
  updateCronJob,
  type CronJobPayload,
} from "@/api/cron";
import type { CronJob } from "@/types/cron/response";
import { reportError } from "@/utils/error";

export default function ManagerCron() {
  const [result, setResult] = useState<Awaited<
    ReturnType<typeof getCronList>
  > | null>(null);
  const [loading, setLoading] = useState(false);
  const [toggling, setToggling] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<CronJob | null>(null);
  const [form] = Form.useForm<JobFormValues>();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setResult(await getCronList());
    } catch (err) {
      message.error(reportError(err, "读取定时任务列表失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const openCreate = () => {
    setEditing(null);
    const firstUserSource = result?.sources.find((s) => s.type === "user");
    form.setFieldsValue({
      type: firstUserSource ? "user" : "system",
      target: firstUserSource?.user || "",
      user: "root",
      schedule: "",
      command: "",
      remark: "",
      enabled: true,
    });
    setFormOpen(true);
  };

  const openEdit = (record: CronJob) => {
    setEditing(record);
    form.setFieldsValue({
      type: record.type,
      target: record.type === "user" ? record.user : record.source,
      user: record.user,
      schedule: record.schedule,
      command: record.command,
      remark: record.remark,
      enabled: record.enabled,
    });
    setFormOpen(true);
  };

  const submit = async () => {
    const values = await form.validateFields();
    const payload: CronJobPayload = {
      type: values.type,
      target: values.target,
      user: values.user,
      schedule: values.schedule,
      command: values.command,
      remark: values.remark,
      enabled: values.enabled,
    };
    try {
      if (editing) {
        await updateCronJob(editing.id, payload);
        message.success("任务已更新");
      } else {
        await createCronJob(payload);
        message.success("任务已创建");
      }
      setFormOpen(false);
      load();
    } catch (err) {
      message.error(reportError(err, "保存失败"), 6);
    }
  };

  const toggle = async (record: CronJob, enabled: boolean) => {
    setToggling(record.id);
    try {
      await toggleCronJob(record.id, enabled);
      message.success(enabled ? "已启用" : "已禁用");
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    } finally {
      setToggling("");
    }
  };

  const remove = async (record: CronJob) => {
    try {
      await deleteCronJob(record.id);
      message.success("任务已删除");
      load();
    } catch (err) {
      message.error(reportError(err, "删除失败"));
    }
  };

  const columns: ColumnsType<CronJob> = [
    {
      title: "来源",
      dataIndex: "source",
      width: 220,
      render: (value: string, record) => (
        <Tooltip title={value}>
          <Tag color={record.type === "user" ? "blue" : "purple"}>
            {record.type === "user"
              ? "用户"
              : record.type === "system"
                ? "系统"
                : "cron.d"}
          </Tag>
          <Typography.Text className="pm-mono" style={{ fontSize: 12 }}>
            {record.type === "user"
              ? `crontab: ${record.user}`
              : value.replace("/etc/", "")}
          </Typography.Text>
        </Tooltip>
      ),
    },
    {
      title: "执行用户",
      dataIndex: "user",
      width: 110,
    },
    {
      title: "调度表达式",
      dataIndex: "schedule",
      width: 150,
      render: (value: string) => (
        <Typography.Text className="pm-mono" copyable>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "命令",
      dataIndex: "command",
      ellipsis: true,
      render: (value: string) => (
        <Typography.Text className="pm-mono" style={{ fontSize: 12 }}>
          {value}
        </Typography.Text>
      ),
    },
    {
      title: "备注",
      dataIndex: "remark",
      width: 160,
      ellipsis: true,
      render: (value: string) => value || "-",
    },
    {
      title: "状态",
      dataIndex: "enabled",
      width: 90,
      render: (enabled: boolean, record) => (
        <Switch
          size="small"
          checked={enabled}
          checkedChildren="启用"
          unCheckedChildren="禁用"
          loading={toggling === record.id}
          onChange={(checked) => toggle(record, checked)}
        />
      ),
    },
    {
      title: "操作",
      key: "action",
      width: 150,
      render: (_: unknown, record) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => openEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="删除该定时任务？"
            description="整行移除，删除后不可恢复"
            onConfirm={() => remove(record)}
          >
            <Button type="link" danger size="small" icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  if (result && !result.available) {
    return (
      <div>
        <PageTitle
          title="定时任务"
          subTitle="管理系统定时任务（用户 crontab / /etc/crontab / /etc/cron.d）"
        />
        <Alert
          type="info"
          showIcon
          message="定时任务管理仅宿主机安装的面板可用"
          description="当前为容器部署，无法管理宿主机 crontab。请使用宿主机方式安装面板。"
        />
      </div>
    );
  }

  return (
    <div>
      <PageTitle
        title="定时任务"
        subTitle="管理系统定时任务（用户 crontab / /etc/crontab / /etc/cron.d）"
        extra={
          <Space size={8}>
            <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
              刷新
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
              新增任务
            </Button>
          </Space>
        }
      />
      <Card size="small">
        <Table<CronJob>
          rowKey="id"
          size="small"
          loading={loading}
          columns={columns}
          dataSource={result?.jobs || []}
          pagination={{ pageSize: 20, showSizeChanger: true }}
          locale={{ emptyText: <Empty description="暂无定时任务" /> }}
        />
      </Card>
      <JobFormModal
        open={formOpen}
        editing={!!editing}
        sources={result?.sources || []}
        form={form}
        onCancel={() => setFormOpen(false)}
        onSubmit={submit}
      />
    </div>
  );
}
