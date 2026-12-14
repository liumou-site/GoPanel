/** 容器运行规格在线更新：CPU / 内存 / Swap / 重启策略 */
import { useEffect, useState } from "react";
import { Alert, Form, InputNumber, Modal, Radio, message } from "antd";
import { getDockerContainerDetail } from "@/api/container";
import { updateDockerContainer } from "@/api/container_ops";
import type { DockerContainerItem } from "@/types/container/response";
import type { DockerContainerDetail } from "@/types/container/detail";
import { reportError } from "@/utils/error";

const RESTART_OPTIONS = [
  { value: "no", label: "不重启" },
  { value: "always", label: "always" },
  { value: "on-failure", label: "on-failure" },
  { value: "unless-stopped", label: "unless-stopped" },
];

const MB = 1024 * 1024;

interface Props {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}

interface FormValues {
  cpu_cores: number;
  memory_mb: number;
  memory_swap_mb: number;
  restart_policy: string;
}

export default function ContainerRuntimeUpdateModal({
  target,
  onClose,
  onDone,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [detail, setDetail] = useState<DockerContainerDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!target) {
      setDetail(null);
      return;
    }
    setLoading(true);
    getDockerContainerDetail(target.id)
      .then((data) => {
        setDetail(data);
        form.setFieldsValue({
          cpu_cores: data.resources.cpu_cores || 0,
          memory_mb: data.resources.memory_bytes
            ? data.resources.memory_bytes / MB
            : 0,
          memory_swap_mb: data.resources.memory_swap_bytes
            ? data.resources.memory_swap_bytes / MB
            : 0,
          restart_policy: data.restart_policy || "no",
        });
      })
      .catch((err) => message.error(reportError(err, "读取容器规格失败")))
      .finally(() => setLoading(false));
  }, [target, form]);

  const submit = async () => {
    if (!target) return;
    const v = await form.validateFields();
    setSubmitting(true);
    try {
      const result = await updateDockerContainer({
        id: target.id,
        nano_cpus: Number(v.cpu_cores || 0),
        memory_bytes: Math.round(Number(v.memory_mb || 0) * MB),
        memory_swap_bytes: Math.round(Number(v.memory_swap_mb || 0) * MB),
        restart_policy: v.restart_policy || "no",
      });
      if (result.warnings?.length) {
        message.warning(result.warnings.join("；"));
      } else {
        message.success("容器规格已更新");
      }
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "更新容器规格失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`调整运行规格：${target?.name ?? ""}`}
      open={!!target}
      onCancel={() => {
        if (!submitting) onClose();
      }}
      onOk={submit}
      okText="应用"
      cancelText="取消"
      confirmLoading={submitting}
      width={520}
      mask={{ closable: false }}
      destroyOnHidden
    >
      <Alert
        type="info"
        showIcon
        message="仅 CPU、内存、Swap 和重启策略可在线生效；端口、环境变量、挂载、网络等需重建容器。"
        style={{ marginBottom: 16 }}
      />
      <Form form={form} layout="vertical" disabled={loading}>
        <Form.Item
          name="cpu_cores"
          label="CPU 核数上限"
          extra="0 表示不限制；支持小数，例如 0.5 核"
        >
          <InputNumber min={0} max={1024} step={0.5} precision={2} />
        </Form.Item>
        <Form.Item
          name="memory_mb"
          label="内存上限（MB）"
          extra="0 表示不限制；运行中下调不能低于当前占用"
        >
          <InputNumber min={0} step={64} precision={0} />
        </Form.Item>
        <Form.Item
          name="memory_swap_mb"
          label="内存 + Swap 上限（MB）"
          extra="0 表示不限制；非 0 时不能小于内存上限"
        >
          <InputNumber min={0} step={64} precision={0} />
        </Form.Item>
        <Form.Item name="restart_policy" label="重启策略">
          <Radio.Group
            options={RESTART_OPTIONS}
            optionType="button"
            buttonStyle="solid"
          />
        </Form.Item>
        {detail && (
          <div style={{ color: "var(--color-text-secondary)", fontSize: 12 }}>
            当前：{detail.resources.cpu_cores || "不限"} 核 /{" "}
            {detail.resources.memory_bytes
              ? `${Math.round(detail.resources.memory_bytes / MB)} MB`
              : "不限"}
          </div>
        )}
      </Form>
    </Modal>
  );
}
