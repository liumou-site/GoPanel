/**
 * 编排快捷重建：操作区「重建」按钮 + 选项确认弹窗 + 后台任务进度。
 *
 * 不修改编排 YAML：勾选「同时拉取最新镜像」时先逐镜像拉取再强制重建容器，
 * 不勾选时只执行 docker compose up -d --force-recreate。两者都创建任务中心
 * 任务（POST /manager/container/compose_recreate），进度弹窗可查看实时日志。
 */
import { useState } from "react";
import { Button, Checkbox, Modal, Typography, message } from "antd";
import { SyncOutlined } from "@ant-design/icons";
import { recreateDockerCompose } from "@/api/container_compose";
import { reportError } from "@/utils/error";
import TaskProgressModal from "./TaskProgressModal";

interface Props {
  /** 当前选中的编排项目名 */
  project: string;
  /** 项目所属引擎端点（多引擎聚合时必传） */
  endpoint?: string;
  /** 任务进度弹窗关闭后回调（刷新编排列表与状态） */
  onFinished?: () => void;
}

export default function ComposeRecreate({
  project,
  endpoint,
  onFinished,
}: Props) {
  const [open, setOpen] = useState(false);
  const [pull, setPull] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [taskId, setTaskId] = useState<string | null>(null);

  const submit = async () => {
    setSubmitting(true);
    try {
      const res = await recreateDockerCompose(project, pull, endpoint);
      setOpen(false);
      setTaskId(res?.task_id || null);
      if (!res?.task_id) {
        message.warning(
          "重建任务已提交，但未返回任务 ID，请到任务中心查看进度",
        );
      }
    } catch (e) {
      message.error(reportError(e, "创建重建任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Button
        size="small"
        icon={<SyncOutlined />}
        onClick={() => {
          setPull(true);
          setOpen(true);
        }}
      >
        重建
      </Button>
      <Modal
        title={`重建编排「${project}」`}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={submit}
        okText="开始重建"
        cancelText="取消"
        confirmLoading={submitting}
        width={480}
        destroyOnHidden
        mask={{ closable: false }}
      >
        <Typography.Paragraph type="secondary">
          将按现有编排文件强制重建容器（docker compose up -d
          --force-recreate），不会修改编排 YAML；重建期间服务会短暂中断。
        </Typography.Paragraph>
        <Checkbox checked={pull} onChange={(e) => setPull(e.target.checked)}>
          同时拉取最新镜像（默认勾选）
        </Checkbox>
        <Typography.Paragraph
          type="secondary"
          style={{ fontSize: 12, marginTop: 8, marginBottom: 0 }}
        >
          {pull
            ? "先解析镜像清单并逐镜像拉取，再重建容器；任务进度中可查看逐层拉取日志。"
            : "跳过拉取，直接使用本地已有镜像重建容器。"}
        </Typography.Paragraph>
      </Modal>
      <TaskProgressModal
        taskId={taskId}
        title={`重建编排：${project}`}
        onClose={() => {
          setTaskId(null);
          onFinished?.();
        }}
      />
    </>
  );
}
