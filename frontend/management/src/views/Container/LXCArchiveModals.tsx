/** LXC 容器模板 / 克隆 / 导出镜像弹窗（操作转后台任务，弹窗内展示进度）。 */
import { useEffect, useState } from "react";
import { Alert, Checkbox, Form, Input, message, Modal } from "antd";
import {
  cloneLXCContainer,
  createLXCTemplate,
  exportLXCContainer,
} from "@/api/lxc_archive";
import type { DockerContainerItem } from "@/types/container/response";
import TaskProgressModal from "./TaskProgressModal";
import { reportError } from "@/utils/error";

const NAME_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/;

function defaultTemplateName(name: string) {
  const stamp = new Date()
    .toISOString()
    .slice(0, 10)
    .replace(/-/g, "")
    .slice(2);
  return `${name.slice(0, 40)}-tpl-${stamp}`;
}

function defaultCloneName(name: string) {
  return `${name.slice(0, 110)}-clone`;
}

/** 把容器制作为本地模板镜像（后台任务；进度弹窗由父组件统一渲染）。 */
export function LXCTemplateModal({
  target,
  onClose,
  onTaskCreated,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onTaskCreated: (taskId: string, title: string) => void;
}) {
  const [name, setName] = useState("");
  const [submitting, setSubmitting] = useState(false);
  useEffect(() => {
    if (target) setName(defaultTemplateName(target.name));
  }, [target]);

  const submit = async () => {
    if (!target) return;
    const value = name.trim();
    if (!NAME_PATTERN.test(value)) {
      message.warning("模板名仅支持字母数字、点、下划线、连字符");
      return;
    }
    setSubmitting(true);
    try {
      const res = await createLXCTemplate({
        name: target.name,
        template_name: value,
      });
      message.success(`模板制作任务已创建：local/${value}`);
      onTaskCreated(res.task_id, `制作模板：${target.name} → ${value}`);
      onClose();
    } catch (err) {
      message.error(reportError(err, "创建模板制作任务失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`制作模板镜像 · ${target?.name ?? ""}`}
      open={!!target}
      width={520}
      okText="开始制作"
      cancelText="取消"
      confirmLoading={submitting}
      onOk={() => void submit()}
      onCancel={() => {
        if (!submitting) onClose();
      }}
      mask={{ closable: false }}
      destroyOnHidden
    >
      <Alert
        type="warning"
        showIcon
        message="制作在后台任务中执行，页面刷新不会中断"
        description="任务会短暂停止容器并把 rootfs 打包到 /opt/gopanel/data/lxc/images/local；完成后自动恢复容器运行。可关闭进度弹窗，稍后在任务中心查看。"
        style={{ marginBottom: 12 }}
      />
      <Form layout="vertical">
        <Form.Item
          label="模板名"
          extra="保存为 local/<模板名>，制作完成后可直接用于创建容器"
        >
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={64}
            placeholder="例如 debian13-clean"
            allowClear
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}

/** 克隆容器：复制 rootfs 与面板附加磁盘，默认不启动新容器。 */
export function LXCCloneModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [name, setName] = useState("");
  const [start, setStart] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [taskId, setTaskId] = useState<string | null>(null);
  // 进度弹窗标题在提交时固化：父组件 onClose 会把 target 置空，实时读 target?.name 会变成空标题
  const [taskTitle, setTaskTitle] = useState("");
  useEffect(() => {
    if (target) {
      setName(defaultCloneName(target.name));
      setStart(false);
    }
  }, [target]);

  const submit = async () => {
    if (!target) return;
    const value = name.trim();
    if (!NAME_PATTERN.test(value)) {
      message.warning("新容器名仅支持字母数字、点、下划线、连字符");
      return;
    }
    setSubmitting(true);
    try {
      const res = await cloneLXCContainer({
        name: target.name,
        new_name: value,
        start,
      });
      setSubmitting(false);
      setTaskTitle(`克隆容器 · ${target.name}`);
      onClose();
      setTaskId(res.task_id);
      return;
    } catch (err) {
      message.error(reportError(err, "克隆容器失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Modal
        title={`克隆容器 · ${target?.name ?? ""}`}
        open={!!target}
        width={540}
        okText="开始克隆"
        cancelText="取消"
        confirmLoading={submitting}
        onOk={() => void submit()}
        onCancel={() => {
          if (!submitting) onClose();
        }}
        mask={{ closable: false }}
        destroyOnHidden
      >
        <Alert
          type="info"
          showIcon
          message="克隆会复制 rootfs 与面板附加磁盘"
          description="新容器分配独立数字 ID，磁盘落在 disk/<新 ID>/；源容器运行中会被短暂停止，完成后自动恢复。复制在后台任务执行，rootfs 较大时可能耗时数分钟。"
          style={{ marginBottom: 12 }}
        />
        <Form layout="vertical">
          <Form.Item label="新容器名">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={128}
              placeholder="new-container"
              allowClear
            />
          </Form.Item>
          <Form.Item>
            <Checkbox
              checked={start}
              onChange={(e) => setStart(e.target.checked)}
            >
              克隆完成后立即启动（静态 IP 容器建议先改网络配置）
            </Checkbox>
          </Form.Item>
        </Form>
      </Modal>
      <TaskProgressModal
        taskId={taskId}
        title={taskTitle}
        onClose={() => setTaskId(null)}
        onTerminal={(task) => {
          if (task.status === "success") {
            message.success("容器克隆完成");
          }
          onDone();
        }}
      />
    </>
  );
}

/** 导出容器 rootfs 为 tar.gz（后台任务打包，任务中心 / 进度弹窗下载）。 */
export function LXCExportModal({
  target,
  onClose,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
}) {
  const [submitting, setSubmitting] = useState(false);
  const [taskId, setTaskId] = useState<string | null>(null);
  const [taskTitle, setTaskTitle] = useState("");

  const submit = async () => {
    if (!target) return;
    setSubmitting(true);
    try {
      const res = await exportLXCContainer(target.name);
      setSubmitting(false);
      setTaskTitle(`导出镜像 · ${target.name}`);
      onClose();
      setTaskId(res.task_id);
      return;
    } catch (err) {
      message.error(reportError(err, "导出镜像失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Modal
        title={`导出镜像 · ${target?.name ?? ""}`}
        open={!!target}
        width={500}
        okText="开始导出"
        cancelText="取消"
        confirmLoading={submitting}
        onOk={() => void submit()}
        onCancel={() => {
          if (!submitting) onClose();
        }}
        mask={{ closable: false }}
        destroyOnHidden
      >
        <Alert
          type="warning"
          showIcon
          message="导出期间容器会短暂停止"
          description="rootfs 打包为 tar.gz 后台任务执行，完成后在进度弹窗或任务中心下载归档（保留 24 小时），可随时关闭页面。"
        />
      </Modal>
      <TaskProgressModal
        taskId={taskId}
        title={taskTitle}
        onClose={() => setTaskId(null)}
      />
    </>
  );
}
