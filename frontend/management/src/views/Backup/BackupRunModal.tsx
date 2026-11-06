/**
 * 立即备份弹窗：选择类型 / 目标 / 账号后发起备份任务。
 */
import { useCallback, useEffect, useState } from "react";
import { AutoComplete, Form, Modal, Select, message } from "antd";
import TaskProgress from "@/components/TaskProgress";
import { reportError } from "@/utils/error";
import {
  createBackupTask,
  getBackupAccounts,
  getBackupTargets,
} from "@/api/backup";
import type { BackupAccount, BackupTarget } from "@/types/backup/response";
import { TARGET_NAMES } from "./backupCommon";

interface BackupRunModalProps {
  open: boolean;
  preselect?: {
    targetType?: string;
    targetId?: string;
    targetPath?: string;
  };
  onClose: () => void;
  onDone: (taskId: string) => void;
}

type TargetKind = "app" | "database" | "directory";

interface FormValues {
  target_type: TargetKind;
  target_id?: number;
  target_path?: string;
  db_name?: string;
  account_ids?: number[];
}

export default function BackupRunModal({
  open,
  preselect,
  onClose,
  onDone,
}: BackupRunModalProps) {
  const [form] = Form.useForm<FormValues>();
  const [kind, setKind] = useState<TargetKind>("app");
  const [targets, setTargets] = useState<BackupTarget[]>([]);
  const [accounts, setAccounts] = useState<BackupAccount[]>([]);
  const [taskId, setTaskId] = useState("");

  const loadTargets = useCallback(async (t: TargetKind) => {
    try {
      setTargets(await getBackupTargets(t));
    } catch (err) {
      reportError(err, "查询备份目标");
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setTaskId("");
    const initialKind = (preselect?.targetType as TargetKind) || "app";
    setKind(initialKind);
    form.setFieldsValue({
      target_type: initialKind,
      target_id: preselect?.targetId ? Number(preselect.targetId) : undefined,
      target_path: preselect?.targetPath,
    });
    void loadTargets(initialKind);
    void getBackupAccounts()
      .then(setAccounts)
      .catch((err) => reportError(err, "查询备份账号"));
  }, [open, preselect, form, loadTargets]);

  const submit = async () => {
    const values = await form.validateFields();
    try {
      const res = await createBackupTask({
        target_type: values.target_type,
        target_id: values.target_id || 0,
        target_path: values.target_path,
        db_name: values.db_name,
        account_ids: values.account_ids,
      });
      setTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "发起备份"));
    }
  };

  return (
    <Modal
      title="立即备份"
      open={open}
      onCancel={() => {
        form.resetFields();
        onClose();
      }}
      footer={
        taskId
          ? null
          : [
              <button
                key="cancel"
                type="button"
                className="backup-ghost-btn"
                onClick={() => {
                  form.resetFields();
                  onClose();
                }}
              >
                取消
              </button>,
              <button
                key="submit"
                type="button"
                className="backup-primary-btn"
                onClick={() => void submit()}
              >
                开始备份
              </button>,
            ]
      }
    >
      {taskId ? (
        <TaskProgress
          taskId={taskId}
          subject="备份"
          onSuccess={() => {
            message.success("备份完成");
            form.resetFields();
            setTaskId("");
            onDone(taskId);
            onClose();
          }}
          onFail={() => {
            setTaskId("");
            onDone("");
          }}
        />
      ) : (
        <Form form={form} layout="vertical">
          <Form.Item
            name="target_type"
            label="目标类型"
            rules={[{ required: true }]}
          >
            <Select
              options={(Object.keys(TARGET_NAMES) as TargetKind[]).map((k) => ({
                value: k,
                label: TARGET_NAMES[k],
              }))}
              onChange={(v: TargetKind) => {
                setKind(v);
                form.setFieldValue("target_id", undefined);
                void loadTargets(v);
              }}
            />
          </Form.Item>
          {kind !== "directory" ? (
            <Form.Item
              name="target_id"
              label={kind === "app" ? "已安装应用" : "数据库实例"}
              rules={[{ required: true, message: "请选择备份目标" }]}
            >
              <Select
                showSearch
                optionFilterProp="label"
                options={targets.map((t) => ({
                  value: t.id,
                  label: `${t.name}（${t.detail}）`,
                }))}
              />
            </Form.Item>
          ) : (
            <Form.Item
              name="target_path"
              label="目录路径"
              tooltip="仅允许面板工作目录与 /opt、/srv、/var/www、/home 下的路径"
              rules={[{ required: true, message: "请输入白名单内的目录路径" }]}
            >
              <AutoComplete
                options={targets.map((t) => ({ value: t.name, label: t.name }))}
                placeholder="输入或选择白名单根目录"
              />
            </Form.Item>
          )}
          {kind === "database" && (
            <Form.Item
              name="db_name"
              label="库名"
              tooltip="留空备份整个实例；MySQL / PostgreSQL 恢复时需要指定库名"
            >
              <AutoComplete
                options={
                  targets.length > 0
                    ? [{ value: "*", label: "整实例（全部库）" }]
                    : []
                }
                placeholder="留空 = 整实例"
              />
            </Form.Item>
          )}
          <Form.Item
            name="account_ids"
            label="上传账号"
            tooltip="不选 = 仅保存到内置本地账号"
          >
            <Select
              mode="multiple"
              allowClear
              placeholder="默认本地账号"
              options={accounts
                .filter((a) => a.enabled)
                .map((a) => ({ value: a.id, label: a.name }))}
            />
          </Form.Item>
        </Form>
      )}
    </Modal>
  );
}
