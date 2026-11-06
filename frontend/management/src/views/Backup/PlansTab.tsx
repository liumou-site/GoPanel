/**
 * 备份计划页签：计划表格（启停 / 立即执行 / 编辑 / 删除）与新建表单。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Button,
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
import { CaretRightOutlined, EditOutlined } from "@ant-design/icons";
import { reportError } from "@/utils/error";
import {
  deleteBackupPlan,
  enableBackupPlan,
  getBackupPlans,
  runBackupPlan,
} from "@/api/backup";
import type { BackupPlan } from "@/types/backup/response";
import { TargetTag, fmtTime } from "./backupCommon";
import PlanFormModal from "./PlanFormModal";

interface PlansTabProps {
  refreshKey: number;
  /** 新建表单受控打开（顶部「新建计划」按钮触发） */
  formOpen: boolean;
  onFormClose: () => void;
  onChanged: () => void;
}

export default function PlansTab({
  refreshKey,
  formOpen,
  onFormClose,
  onChanged,
}: PlansTabProps) {
  const [rows, setRows] = useState<BackupPlan[]>([]);
  const [loading, setLoading] = useState(false);
  const [editing, setEditing] = useState<BackupPlan | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setRows(await getBackupPlans());
    } catch (err) {
      reportError(err, "查询备份计划");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  const handleRun = async (plan: BackupPlan) => {
    try {
      await runBackupPlan(plan.id);
      message.success(`计划「${plan.name}」已触发执行`);
      void load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "执行计划"));
    }
  };

  const handleDelete = async (plan: BackupPlan) => {
    try {
      await deleteBackupPlan(plan.id);
      message.success("计划已删除");
      void load();
      onChanged();
    } catch (err) {
      message.error(reportError(err, "删除计划"));
    }
  };

  const columns: ColumnsType<BackupPlan> = [
    {
      title: "名称",
      dataIndex: "name",
      ellipsis: true,
      render: (v: string, plan) => (
        <Space size={4}>
          <span>{v}</span>
          {plan.running && <Tag color="processing">执行中</Tag>}
        </Space>
      ),
    },
    {
      title: "类型",
      dataIndex: "target_type",
      width: 90,
      render: (v: string) => <TargetTag type={v} />,
    },
    {
      title: "目标",
      dataIndex: "target_count",
      width: 80,
      render: (v: number) => (v === 0 ? "全部" : `${v} 个`),
    },
    {
      title: "cron",
      dataIndex: "spec",
      width: 120,
      render: (v: string) => <Typography.Text code>{v}</Typography.Text>,
    },
    {
      title: "保留",
      dataIndex: "retention",
      width: 70,
      render: (v: number) => `${v} 份`,
    },
    {
      title: "账号",
      dataIndex: "account_cnt",
      width: 80,
      render: (v: number) => (v === 0 ? "本地" : `${v} 个`),
    },
    {
      title: "启用",
      dataIndex: "enabled",
      width: 70,
      render: (v: boolean, plan) => (
        <Switch
          size="small"
          checked={v}
          onChange={(checked) =>
            void enableBackupPlan(plan.id, checked)
              .then(() => {
                void load();
                onChanged();
              })
              .catch((err) => message.error(reportError(err, "切换计划状态")))
          }
        />
      ),
    },
    {
      title: "下次执行",
      dataIndex: "next_run_at",
      width: 165,
      render: (v: number) => fmtTime(v),
    },
    {
      title: "最近结果",
      dataIndex: "last_status",
      width: 150,
      render: (v: string, plan) => {
        if (!v) return "—";
        return (
          <Tooltip title={plan.last_message}>
            <Tag color={v === "success" ? "success" : "error"}>
              {v === "success" ? "成功" : "失败"}
            </Tag>
          </Tooltip>
        );
      },
    },
    {
      title: "操作",
      key: "actions",
      width: 170,
      render: (_, plan) => (
        <Space size={0}>
          <Button
            type="link"
            size="small"
            icon={<CaretRightOutlined />}
            disabled={!plan.enabled || plan.running}
            onClick={() => void handleRun(plan)}
          >
            执行
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => setEditing(plan)}
          >
            编辑
          </Button>
          <Popconfirm
            title="删除该计划？（历史备份记录保留）"
            onConfirm={() => void handleDelete(plan)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={false}
      />
      <PlanFormModal
        open={formOpen || !!editing}
        plan={editing}
        onClose={() => {
          setEditing(null);
          onFormClose();
        }}
        onSaved={() => {
          void load();
          onChanged();
        }}
      />
    </div>
  );
}
