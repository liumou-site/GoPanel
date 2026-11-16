/** 一键更新对话框：确认后创建后台更新任务并展示实时进度。
 *
 *  更新保留安装时确定的全部自定义参数（应用选项 / .env / 挂载路径 / 端口 /
 *  数据库关联 / AI 绑定），只替换主程序：docker 拉新镜像重建容器，binary
 *  替换可执行文件并按原有运行状态重启。 */
import { useEffect, useState } from "react";
import { Alert, Modal, Typography, message } from "antd";
import { upgradeStoreInstalled } from "@/api/storeInstalled";
import TaskProgress from "@/components/TaskProgress";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";

const { Paragraph, Text } = Typography;

interface UpgradeModalProps {
  open: boolean;
  record: StoreInstalledItem | null;
  onClose: () => void;
  /** 更新成功后回调（刷新列表与统计） */
  onSuccess: () => void;
}

export default function UpgradeModal({
  open,
  record,
  onClose,
  onSuccess,
}: UpgradeModalProps) {
  /** 后台更新任务 ID：创建后进入进度轮询 */
  const [taskId, setTaskId] = useState("");
  const [submitting, setSubmitting] = useState(false);

  // 每次打开都从「确认」开始，不复用上一次的任务进度
  useEffect(() => {
    if (!open) {
      setTaskId("");
      setSubmitting(false);
    }
  }, [open]);

  const start = async () => {
    if (!record) {
      return;
    }
    setSubmitting(true);
    try {
      const res = await upgradeStoreInstalled(record.id);
      setTaskId(res.task_id);
    } catch (err) {
      message.error(reportError(err, "创建更新任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const binary = record?.type === "binary";
  return (
    <Modal
      open={open}
      width={720}
      title={record ? `更新 ${record.app_name || record.ident}` : "更新应用"}
      okText="开始更新"
      cancelText="取消"
      confirmLoading={submitting}
      // 任务已创建后只保留进度区（终止入口在进度组件里）
      footer={taskId ? null : undefined}
      onOk={start}
      onCancel={onClose}
    >
      {taskId ? (
        <TaskProgress
          taskId={taskId}
          subject="更新"
          onSuccess={() => {
            message.success("更新完成，应用已切换到新版本");
            onSuccess();
            onClose();
          }}
          onFail={(task) =>
            message.error(task.error_msg || "更新失败，详见任务日志")
          }
        />
      ) : (
        <>
          <Alert
            type="info"
            showIcon
            message="更新会保留你已配置的参数"
            description="应用选项、.env 变量、挂载路径、端口、数据库关联与 AI 绑定均沿用当前安装，只替换主程序。"
            style={{ marginBottom: 16 }}
          />
          <Paragraph>
            <Text strong>版本：</Text>
            {record?.version || "—"} → 平台最新版本
          </Paragraph>
          <Paragraph style={{ marginBottom: 0 }}>
            <Text strong>执行方式：</Text>
            {binary
              ? "下载新归档并替换可执行文件；原服务在运行则自动重启"
              : "拉取新镜像并重建容器"}
          </Paragraph>
        </>
      )}
    </Modal>
  );
}
