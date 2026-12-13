/** LXC 容器 CPU / 内存规格调整弹窗：查询当前规格 → 修改 → 热更新 cgroup。 */
import {
  Alert,
  App,
  Descriptions,
  Form,
  InputNumber,
  Modal,
  Spin,
  Tag,
  message,
} from "antd";
import { useEffect, useState } from "react";
import { getLXCResource, updateLXCResource } from "@/api/lxc_resource";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCResourceInfo } from "@/types/container/lxc_resource";
import { reportError } from "@/utils/error";
import { formatBytes } from "@/utils/format";

const MIB = 1024 * 1024;

/** 字节转 MiB，向上取整避免显示 511.99 MiB 这类值 */
function toMiB(bytes: number) {
  return bytes > 0 ? Math.ceil(bytes / MIB) : 0;
}

export function LXCResourceModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const { modal } = App.useApp();
  const [info, setInfo] = useState<LXCResourceInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [cores, setCores] = useState(0);
  const [memoryMB, setMemoryMB] = useState(0);
  const [swapMB, setSwapMB] = useState(0);

  useEffect(() => {
    if (!target) return;
    let cancelled = false;
    setInfo(null);
    setLoading(true);
    void getLXCResource(target.id)
      .then((next) => {
        if (cancelled) return;
        setInfo(next);
        setCores(next.cpu_cores);
        setMemoryMB(toMiB(next.memory_limit_bytes));
        setSwapMB(toMiB(next.swap_limit_bytes));
      })
      .catch((err) => {
        if (!cancelled) message.error(reportError(err, "读取容器规格失败"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [target]);

  const run = async () => {
    if (!target || !info) return;
    const memoryBytes = Math.max(0, Math.round(memoryMB)) * MIB;
    const swapBytes = Math.max(0, Math.round(swapMB)) * MIB;
    if (memoryBytes > 0 && memoryBytes < 32 * MIB) {
      message.warning("内存不能小于 32 MiB；填 0 表示不限制");
      return;
    }
    if (memoryBytes > info.host_memory_bytes) {
      message.warning("内存上限不能超过宿主机总内存");
      return;
    }
    if (cores > info.host_cpus) {
      message.warning(`CPU 核数不能超过宿主机 ${info.host_cpus} 核`);
      return;
    }
    setLoading(true);
    try {
      const next = await updateLXCResource({
        name: target.id,
        cpu_cores: Math.round(cores),
        memory_limit_bytes: memoryBytes,
        swap_limit_bytes: swapBytes,
      });
      message.success(
        `容器 ${next.name} 规格已更新` +
          (next.running ? "（运行中已热更新）" : "（启动后生效）"),
      );
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "调整容器规格失败"));
    } finally {
      setLoading(false);
    }
  };

  const confirm = () => {
    if (!info) return;
    modal.confirm({
      title: `确认调整 ${target?.name ?? ""} 的 CPU / 内存规格？`,
      content: info.running
        ? "运行中的容器会立即通过 cgroup 热更新，CPU 核数按 cpuset 绑定；内存上限不能低于当前占用。"
        : "容器当前未运行，规格会写入配置，下次启动时生效。",
      okText: "保存",
      cancelText: "取消",
      onOk: () => run(),
    });
  };

  const unlimited = (value: number) => (value > 0 ? `${value} 核` : "不限");
  const memLabel = (bytes: number) => (bytes > 0 ? formatBytes(bytes) : "不限");

  return (
    <Modal
      open={!!target}
      width={680}
      title={`调整规格${target ? ` · ${target.name}` : ""}`}
      onCancel={onClose}
      onOk={confirm}
      okText="保存"
      okButtonProps={{ disabled: !info }}
      confirmLoading={loading}
      destroyOnHidden
    >
      {loading && !info ? (
        <Spin tip="正在读取容器规格…">
          <div style={{ height: 120 }} />
        </Spin>
      ) : info ? (
        <>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="容器状态">
              <Tag color={info.running ? "green" : "default"}>
                {info.running ? "运行中" : "已停止"}
              </Tag>
            </Descriptions.Item>
            <Descriptions.Item label="cgroup">
              v{info.cgroup_version}
            </Descriptions.Item>
            <Descriptions.Item label="当前 CPU 规格">
              {unlimited(info.cpu_cores)}
            </Descriptions.Item>
            <Descriptions.Item label="CPU 使用率">
              {info.running ? `${info.cpu_usage_percent.toFixed(2)}%` : "-"}
            </Descriptions.Item>
            <Descriptions.Item label="当前内存上限">
              {memLabel(info.memory_limit_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="当前内存使用">
              {formatBytes(info.memory_usage_bytes)}
              {info.memory_limit_bytes > 0
                ? `（${info.memory_usage_percent.toFixed(2)}%）`
                : ""}
            </Descriptions.Item>
            <Descriptions.Item label="当前 Swap 上限">
              {memLabel(info.swap_limit_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="宿主机规格">
              {info.host_cpus} 核 / {formatBytes(info.host_memory_bytes)}
            </Descriptions.Item>
          </Descriptions>
          <Alert
            type="info"
            showIcon
            style={{ marginTop: 12 }}
            message="CPU 规格按 cpuset 绑定逻辑核"
            description={`填写 0 表示不限制；内存和 Swap 填 0 也表示不限制。宿主机共 ${info.host_cpus} 个逻辑核。`}
          />
          <Form layout="vertical" style={{ marginTop: 12 }}>
            <Form.Item
              label="CPU 核数"
              extra="0 = 不限制；保留现有 cpuset 语义"
            >
              <InputNumber
                min={0}
                max={info.host_cpus}
                precision={0}
                value={cores}
                onChange={(v) => setCores(Number(v ?? 0))}
                addonAfter="核"
                style={{ width: "100%" }}
              />
            </Form.Item>
            <Form.Item
              label="内存上限"
              extra="0 = 不限制；运行中不能低于当前使用量 + 8 MiB"
            >
              <InputNumber
                min={0}
                precision={0}
                value={memoryMB}
                onChange={(v) => setMemoryMB(Number(v ?? 0))}
                addonAfter="MiB"
                style={{ width: "100%" }}
              />
            </Form.Item>
            <Form.Item label="Swap 上限" extra="0 = 不限制">
              <InputNumber
                min={0}
                precision={0}
                value={swapMB}
                onChange={(v) => setSwapMB(Number(v ?? 0))}
                addonAfter="MiB"
                style={{ width: "100%" }}
              />
            </Form.Item>
          </Form>
        </>
      ) : null}
    </Modal>
  );
}
