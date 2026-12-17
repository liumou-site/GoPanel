/** 容器「更多」操作弹窗：重命名 / 提交为镜像 / 优雅停止（对齐 1Panel 更多菜单） */

import { useEffect, useState } from "react";
import { Form, Input, InputNumber, message, Modal } from "antd";
import {
  commitDockerContainer,
  dockerContainerAction,
  renameDockerContainer,
} from "@/api/container_ops";
import type { DockerContainerItem } from "@/types/container/response";
import TaskProgressModal from "./TaskProgressModal";
import { reportError } from "@/utils/error";

/** 容器名规则（与创建容器一致） */
const NAME_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/;

interface RenameModalProps {
  /** 待重命名的容器（null 关闭） */
  target: DockerContainerItem | null;
  onClose: () => void;
  /** 重命名成功（父组件刷新列表） */
  onDone: () => void;
}

/** 重命名容器弹窗 */
export function ContainerRenameModal({
  target,
  onClose,
  onDone,
}: RenameModalProps) {
  const [name, setName] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    setName(target?.name ?? "");
  }, [target]);

  const doRename = async (trimmed: string) => {
    if (!target) {
      return;
    }
    setSubmitting(true);
    try {
      await renameDockerContainer(target.id, trimmed);
      message.success(`已重命名为 ${trimmed}`);
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "重命名容器失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const submit = async () => {
    if (!target) {
      return;
    }
    const trimmed = name.trim();
    if (!trimmed || !NAME_PATTERN.test(trimmed)) {
      message.warning("容器名不合法（字母数字开头，仅含字母数字 _ . -）");
      return;
    }
    // LXC 改名需要重命名宿主机目录：运行中的容器必须先停止并在改名后重启，
    // 不能静默打断容器内服务，需用户明确确认后再执行。
    const active = target.state === "running" || target.state === "paused";
    if (target.engine === "lxc" && active) {
      Modal.confirm({
        title: `重命名运行中的容器：${target.name}`,
        content: `容器「${target.name}」正在运行，重命名需要先停止容器并在改名后重新启动，期间容器内服务会短暂中断。是否继续？`,
        okText: "确认并重启",
        cancelText: "取消",
        onOk: () => doRename(trimmed),
      });
      return;
    }
    await doRename(trimmed);
  };

  return (
    <Modal
      title={`重命名容器：${target?.name ?? ""}`}
      open={!!target}
      onCancel={() => {
        if (!submitting) {
          onClose();
        }
      }}
      onOk={submit}
      okText="确认"
      cancelText="取消"
      confirmLoading={submitting}
      width={440}
      mask={{ closable: false }}
      destroyOnHidden
    >
      <Input
        value={name}
        onChange={(e) => setName(e.target.value)}
        onPressEnter={submit}
        maxLength={128}
        placeholder="新容器名"
        allowClear
      />
    </Modal>
  );
}

interface CommitModalProps {
  /** 待提交的容器（null 关闭） */
  target: DockerContainerItem | null;
  onClose: () => void;
  /** 提交任务创建成功 / 终态后（父组件刷新列表） */
  onDone: () => void;
}

interface CommitFormValues {
  repo: string;
  tag?: string;
  author?: string;
  comment?: string;
}

/** 提交容器为镜像弹窗（后台任务执行 docker commit，弹窗内跟踪进度） */
export function ContainerCommitModal({
  target,
  onClose,
  onDone,
}: CommitModalProps) {
  const [form] = Form.useForm<CommitFormValues>();
  const [submitting, setSubmitting] = useState(false);
  const [taskId, setTaskId] = useState<string | null>(null);

  const submit = async () => {
    if (!target) {
      return;
    }
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      const res = await commitDockerContainer({
        id: target.id,
        repo: v.repo,
        tag: v.tag || undefined,
        author: v.author || undefined,
        comment: v.comment || undefined,
      });
      // 提交转入后台任务：关掉参数弹窗，用进度弹窗跟踪提交过程
      setSubmitting(false);
      onClose();
      setTaskId(res.task_id);
      return;
    } catch (err) {
      message.error(reportError(err, "提交容器为镜像失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Modal
        title={`提交为镜像：${target?.name ?? ""}`}
        open={!!target}
        onCancel={() => {
          if (!submitting) {
            onClose();
          }
        }}
        onOk={submit}
        okText="提交"
        cancelText="取消"
        confirmLoading={submitting}
        width={480}
        mask={{ closable: false }}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" preserve={false}>
          <Form.Item
            name="repo"
            label="镜像仓库名"
            rules={[{ required: true, message: "请输入镜像仓库名" }]}
            extra="可含 registry 前缀，例如 my-registry.com/ops/web"
          >
            <Input placeholder="例如 ops/web-backup" allowClear />
          </Form.Item>
          <Form.Item name="tag" label="标签" extra="留空默认 latest">
            <Input placeholder="latest" allowClear />
          </Form.Item>
          <Form.Item name="author" label="作者（可选）">
            <Input placeholder="例如 ops-team" allowClear />
          </Form.Item>
          <Form.Item name="comment" label="提交说明（可选）">
            <Input.TextArea rows={2} placeholder="记录本次提交的改动" />
          </Form.Item>
        </Form>
      </Modal>
      <TaskProgressModal
        taskId={taskId}
        title={`提交为镜像：${target?.name ?? ""}`}
        onClose={() => setTaskId(null)}
        onTerminal={(task) => {
          if (task.status === "success") {
            message.success(
              task.result || `已提交为镜像 ${target?.name ?? ""}`,
            );
          }
          onDone();
        }}
      />
    </>
  );
}

interface StopModalProps {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}

interface StopFormValues {
  timeout: number;
  signal: string;
}

/** 优雅停止：自定义超时与信号，避免默认等待时间不符合业务停机流程 */
export function ContainerStopModal({
  target,
  onClose,
  onDone,
}: StopModalProps) {
  const [form] = Form.useForm<StopFormValues>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (target) {
      form.setFieldsValue({ timeout: 30, signal: "SIGTERM" });
    }
  }, [target, form]);

  const submit = async () => {
    if (!target) return;
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      await dockerContainerAction(target.id, "stop", {
        timeout: v.timeout,
        signal: v.signal?.trim() || undefined,
      });
      message.success("已发送停止请求");
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "停止容器失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`停止容器：${target?.name ?? ""}`}
      open={!!target}
      onCancel={() => {
        if (!submitting) onClose();
      }}
      onOk={submit}
      okText="停止"
      cancelText="取消"
      confirmLoading={submitting}
      width={460}
      mask={{ closable: false }}
      destroyOnHidden
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="timeout"
          label="优雅等待（秒）"
          extra="-1 表示一直等待；0 表示使用引擎默认；建议 10-60 秒"
        >
          <InputNumber
            min={-1}
            max={3600}
            precision={0}
            style={{ width: "100%" }}
          />
        </Form.Item>
        <Form.Item
          name="signal"
          label="停止信号"
          extra="默认 SIGTERM；部分服务可改用 SIGINT / SIGQUIT"
        >
          <Input placeholder="SIGTERM" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
