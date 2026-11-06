/**
 * 备份计划表单弹窗：类型 / 目标 / cron（含预设） / 保留份数 / 重试 / 账号。
 */
import { useEffect, useState } from "react";
import { Form, Input, InputNumber, Modal, Select, message } from "antd";
import { reportError } from "@/utils/error";
import {
  createBackupPlan,
  getBackupAccounts,
  getBackupTargets,
  updateBackupPlan,
} from "@/api/backup";
import type { PlanPayload } from "@/types/backup/request";
import type {
  BackupAccount,
  BackupPlan,
  BackupTarget,
} from "@/types/backup/response";
import { TARGET_NAMES } from "./backupCommon";

interface PlanFormModalProps {
  open: boolean;
  plan: BackupPlan | null;
  onClose: () => void;
  onSaved: () => void;
}

type TargetKind = "app" | "database" | "directory";

interface FormValues {
  name: string;
  target_type: TargetKind;
  target_selection?: number[];
  spec: string;
  account_selection?: number[];
  retention: number;
  retry: number;
  remark: string;
}

/** cron 预设 */
const SPEC_PRESETS: { label: string; value: string; hint: string }[] = [
  { label: "每天 02:00", value: "0 2 * * *", hint: "每日凌晨备份" },
  { label: "每周日 03:00", value: "0 3 * * 0", hint: "每周备份" },
  { label: "每 6 小时", value: "0 */6 * * *", hint: "高频备份" },
  { label: "每 30 分钟", value: "*/30 * * * *", hint: "极高频（小数据量）" },
];

export default function PlanFormModal({
  open,
  plan,
  onClose,
  onSaved,
}: PlanFormModalProps) {
  const [form] = Form.useForm<FormValues>();
  const [kind, setKind] = useState<TargetKind>("app");
  const [targets, setTargets] = useState<BackupTarget[]>([]);
  const [accounts, setAccounts] = useState<BackupAccount[]>([]);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (plan) {
      setKind(plan.target_type);
      form.setFieldsValue({
        name: plan.name,
        target_type: plan.target_type,
        target_selection: plan.target_count
          ? plan.target_ids.split(",").map(Number).filter(Boolean)
          : [],
        spec: plan.spec,
        account_selection: plan.account_ids
          ? plan.account_ids.split(",").map(Number).filter(Boolean)
          : [],
        retention: plan.retention,
        retry: plan.retry,
        remark: plan.remark,
      });
    } else {
      setKind("app");
      form.resetFields();
      form.setFieldsValue({ target_type: "app", retention: 7, retry: 1 });
    }
  }, [open, plan, form]);

  useEffect(() => {
    if (!open) return;
    void getBackupTargets(kind)
      .then(setTargets)
      .catch((err) => reportError(err, "查询备份目标"));
    void getBackupAccounts()
      .then(setAccounts)
      .catch((err) => reportError(err, "查询备份账号"));
  }, [open, kind]);

  const buildPayload = (values: FormValues): PlanPayload => ({
    name: values.name.trim(),
    target_type: values.target_type,
    target_ids: values.target_selection?.length
      ? values.target_selection.join(",")
      : "all",
    spec: values.spec.trim(),
    account_ids: values.account_selection?.length
      ? values.account_selection.join(",")
      : "",
    retention: values.retention,
    retry: values.retry,
    remark: values.remark?.trim(),
  });

  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      if (plan) {
        await updateBackupPlan(plan.id, buildPayload(values));
        message.success("计划已更新");
      } else {
        await createBackupPlan(buildPayload(values));
        message.success("计划已创建");
      }
      form.resetFields();
      onSaved();
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存备份计划"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={plan ? "编辑备份计划" : "新建备份计划"}
      open={open}
      onCancel={() => {
        form.resetFields();
        onClose();
      }}
      okText={plan ? "保存" : "创建"}
      confirmLoading={saving}
      onOk={() => void submit()}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="name"
          label="计划名称"
          rules={[{ required: true, message: "请输入计划名称" }]}
        >
          <Input maxLength={120} placeholder="如：应用每日备份" />
        </Form.Item>
        <Form.Item
          name="target_type"
          label="目标类型"
          rules={[{ required: true }]}
        >
          <Select
            disabled={!!plan}
            options={(Object.keys(TARGET_NAMES) as TargetKind[]).map((k) => ({
              value: k,
              label: TARGET_NAMES[k],
            }))}
            onChange={(v: TargetKind) => {
              setKind(v);
              form.setFieldValue("target_selection", []);
            }}
          />
        </Form.Item>
        <Form.Item
          name="target_selection"
          label="备份目标"
          tooltip="不选 = 全部目标"
        >
          <Select
            mode="multiple"
            allowClear
            placeholder="全部目标"
            options={targets.map((t) => ({
              value: t.id,
              label: `${t.name}（${t.detail}）`,
            }))}
          />
        </Form.Item>
        <Form.Item
          name="spec"
          label="cron 表达式（分 时 日 月 周）"
          rules={[
            { required: true, message: "请输入 cron 表达式" },
            {
              pattern: /^\S+\s+\S+\s+\S+\s+\S+\s+\S+$/,
              message: "须为 5 段 cron 表达式",
            },
          ]}
        >
          <Input placeholder="0 2 * * *" />
        </Form.Item>
        <Form.Item label="预设">
          <Select
            placeholder="选择常用周期"
            allowClear
            options={SPEC_PRESETS.map((p) => ({
              value: p.value,
              label: `${p.label}（${p.hint}）`,
            }))}
            onChange={(v) => form.setFieldValue("spec", v)}
          />
        </Form.Item>
        <Form.Item
          name="retention"
          label="保留份数"
          tooltip="同一计划同一目标最多保留的备份份数，超出自动清理"
          rules={[{ required: true }]}
        >
          <InputNumber min={1} max={999} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item name="retry" label="失败重试次数">
          <InputNumber min={0} max={10} style={{ width: "100%" }} />
        </Form.Item>
        <Form.Item
          name="account_selection"
          label="上传账号"
          tooltip="不选 = 仅保存到内置本地账号"
        >
          <Select
            mode="multiple"
            allowClear
            placeholder="默认本地账号"
            options={accounts
              .filter((a) => a.enabled && a.type === "S3")
              .map((a) => ({ value: a.id, label: a.name }))}
          />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input maxLength={255} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
