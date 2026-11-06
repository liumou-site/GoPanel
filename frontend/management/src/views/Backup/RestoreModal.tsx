/**
 * 恢复确认弹窗：展示备份元信息，输入目标名称二次确认后发起恢复任务。
 */
import { useState } from "react";
import { Alert, Input, Modal, Space, Tag, Typography, message } from "antd";
import TaskProgress from "@/components/TaskProgress";
import { reportError } from "@/utils/error";
import { createRestoreTask } from "@/api/backup";
import type { BackupRecordView } from "@/types/backup/response";
import { TARGET_NAMES, fmtTime, humanSize } from "./backupCommon";

interface RestoreModalProps {
  record: BackupRecordView | null;
  onClose: () => void;
  onDone: () => void;
}

export default function RestoreModal({
  record,
  onClose,
  onDone,
}: RestoreModalProps) {
  const [confirmText, setConfirmText] = useState("");
  const [taskId, setTaskId] = useState("");

  if (!record) return null;
  const matched = confirmText === record.target_name;
  const running = taskId !== "";

  const submit = async () => {
    try {
      const res = await createRestoreTask({ record_id: record.id });
      setTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "发起恢复"));
    }
  };

  return (
    <Modal
      title={`恢复备份 #${record.id}`}
      open={!!record}
      onCancel={() => {
        setConfirmText("");
        setTaskId("");
        onClose();
      }}
      footer={
        running
          ? null
          : [
              <Typography.Text
                key="cancel"
                onClick={() => {
                  setConfirmText("");
                  onClose();
                }}
              >
                取消
              </Typography.Text>,
            ]
      }
    >
      {running ? (
        <TaskProgress
          taskId={taskId}
          subject="恢复"
          onSuccess={() => {
            message.success("恢复完成");
            setConfirmText("");
            setTaskId("");
            onDone();
            onClose();
          }}
          onFail={() => {
            setTaskId("");
            onDone();
          }}
        />
      ) : (
        <Space direction="vertical" style={{ width: "100%" }} size={12}>
          <Alert
            type="warning"
            showIcon
            message="恢复会覆盖目标当前数据"
            description="应用恢复会停止服务、替换工作目录并还原关联数据库；恢复前会自动打回滚快照。"
          />
          <Space size={8} wrap>
            <Tag color="blue">{TARGET_NAMES[record.target_type]}</Tag>
            <Typography.Text strong>{record.target_name}</Typography.Text>
            <Typography.Text type="secondary">
              {fmtTime(record.created)} · {humanSize(record.size)}
            </Typography.Text>
          </Space>
          <div>
            <Typography.Paragraph type="secondary" style={{ marginBottom: 4 }}>
              请输入目标名称{" "}
              <Typography.Text code>{record.target_name}</Typography.Text>{" "}
              以确认：
            </Typography.Paragraph>
            <Input
              value={confirmText}
              onChange={(e) => setConfirmText(e.target.value)}
              placeholder={record.target_name}
            />
          </div>
          <Typography.Text type={matched ? "secondary" : "danger"}>
            {matched ? "确认匹配，可以执行恢复" : "输入与目标名称不一致"}
          </Typography.Text>
        </Space>
      )}
      {!running && (
        <div style={{ marginTop: 16, textAlign: "right" }}>
          <button
            type="button"
            className="backup-danger-btn"
            disabled={!matched}
            onClick={() => void submit()}
          >
            确认恢复
          </button>
        </div>
      )}
    </Modal>
  );
}
