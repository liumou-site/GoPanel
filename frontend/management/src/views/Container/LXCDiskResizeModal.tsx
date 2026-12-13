/** LXC 容器磁盘扩容弹窗：查询当前容量 → 选择目标容量 → 迁移/扩展。 */
import {
  Alert,
  App,
  Descriptions,
  Form,
  InputNumber,
  Modal,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import { useEffect, useState } from "react";
import { getLXCDisk, resizeLXCDisk } from "@/api/lxc_disk";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCDiskInfo } from "@/types/container/lxc_disk";
import { reportError } from "@/utils/error";
import { formatBytes } from "@/utils/format";

const { Text } = Typography;
const GB = 1024 * 1024 * 1024;

/** 目录型 rootfs 的默认目标容量：没有当前容量时给 50GB */
function defaultTargetGB(info: LXCDiskInfo | null) {
  if (!info || info.capacity_bytes <= 0) return 50;
  return Math.max(1, Math.ceil(info.capacity_bytes / GB) + 10);
}

/** 写请求被网络中断时，用容量变化确认后端是否已经完成扩容。 */
async function verifyResized(name: string, beforeBytes: number) {
  for (let i = 0; i < 4; i += 1) {
    try {
      const next = await getLXCDisk(name);
      if (next.capacity_bytes > beforeBytes) return next;
    } catch {
      // 网络状态切换期间查询也可能失败，稍后重试。
    }
    await new Promise((resolve) => setTimeout(resolve, 1500));
  }
  return null;
}

export function LXCDiskResizeModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const { modal } = App.useApp();
  const [info, setInfo] = useState<LXCDiskInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [targetGb, setTargetGb] = useState(50);

  useEffect(() => {
    if (!target) return;
    let cancelled = false;
    setInfo(null);
    setLoading(true);
    void getLXCDisk(target.id)
      .then((next) => {
        if (cancelled) return;
        setInfo(next);
        setTargetGb(defaultTargetGB(next));
      })
      .catch((err) => {
        if (!cancelled) message.error(reportError(err, "读取磁盘容量失败"));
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
    const bytes = Math.round(targetGb) * GB;
    if (bytes <= info.capacity_bytes) {
      message.warning("目标容量必须大于当前容量");
      return;
    }
    if (
      info.rootfs_type === "dir" &&
      bytes < info.used_bytes + 512 * 1024 * 1024
    ) {
      message.warning("目标容量过小，至少需要覆盖已用空间并留出 512MB 余量");
      return;
    }
    setLoading(true);
    try {
      const res = await resizeLXCDisk({ name: target.id, target_bytes: bytes });
      message.success(
        `容器 ${res.name} 已扩容至 ${formatBytes(res.capacity_bytes)}` +
          (res.backup_path ? "，原 rootfs 已保留为备份" : ""),
      );
      onDone();
      onClose();
    } catch (err) {
      // 扩容会短暂停止容器，宿主网络状态变化可能让浏览器把进行中的请求判为
      // Network Error；此时后端可能已经成功，重新查询容量确认结果。
      const after = await verifyResized(target.id, info.capacity_bytes);
      if (after) {
        message.success(
          `容器 ${target.name} 已扩容至 ${formatBytes(after.capacity_bytes)}`,
        );
        onDone();
        onClose();
        return;
      }
      message.error(reportError(err, "LXC 磁盘扩容失败"));
    } finally {
      setLoading(false);
    }
  };

  const confirm = () => {
    if (!info) return;
    modal.confirm({
      title: `确认扩容 ${target?.name ?? ""} 至 ${targetGb}GB？`,
      content:
        info.rootfs_type === "dir"
          ? "目录型 rootfs 会复制为独立 loop 镜像，复制期间容器停止，完成后自动恢复；原目录保留为备份。"
          : "loop 镜像会原地扩展；运行中的容器会先停止，完成后自动恢复。",
      okText: "开始扩容",
      cancelText: "取消",
      onOk: () => run(),
    });
  };

  return (
    <Modal
      open={!!target}
      width={640}
      title={`磁盘扩容${target ? ` · ${target.name}` : ""}`}
      onCancel={onClose}
      onOk={confirm}
      okText="扩容"
      okButtonProps={{ disabled: !info?.can_resize }}
      confirmLoading={loading}
      destroyOnHidden
    >
      {loading && !info ? (
        <Spin tip="正在读取磁盘信息…">
          <div style={{ height: 120 }} />
        </Spin>
      ) : info ? (
        <>
          ID：<Text copyable>{info.name}</Text>
          <Descriptions
            column={2}
            size="small"
            bordered
            style={{ marginTop: 12 }}
          >
            <Descriptions.Item label="rootfs 类型">
              <Tag color={info.rootfs_type === "dir" ? "orange" : "blue"}>
                {info.rootfs_type || "-"}
              </Tag>
            </Descriptions.Item>
            <Descriptions.Item label="扩容方式">
              {info.resize_mode === "convert_loop"
                ? "转独立 loop 镜像"
                : info.resize_mode === "grow_loop"
                  ? "原地扩展"
                  : "不支持"}
            </Descriptions.Item>
            <Descriptions.Item label="当前容量">
              {info.capacity_bytes > 0
                ? formatBytes(info.capacity_bytes)
                : "目录型（共用宿主机）"}
            </Descriptions.Item>
            <Descriptions.Item label="已用空间">
              {formatBytes(info.used_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="文件系统可用">
              {info.rootfs_type === "dir"
                ? "与宿主机共用"
                : formatBytes(info.available_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="宿主可用">
              {formatBytes(info.host_free_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="rootfs 路径" span={2}>
              <Text copyable>{info.rootfs_path || "-"}</Text>
            </Descriptions.Item>
          </Descriptions>
          {!info.can_resize ? (
            <Alert
              type="error"
              showIcon
              style={{ marginTop: 12 }}
              message="当前 rootfs 不支持扩容"
              description={info.reason}
            />
          ) : (
            <Alert
              type="warning"
              showIcon
              style={{ marginTop: 12 }}
              message="扩容期间容器会停止"
              description={
                info.rootfs_type === "dir"
                  ? "目录型 rootfs 会复制为独立 loop 镜像并扩展，原目录保留为备份；大容量镜像为稀疏文件，写满会影响宿主机。"
                  : "将扩展 loop 镜像及其中文件系统；请确认没有正在写入的任务。"
              }
            />
          )}
          <Form layout="vertical" style={{ marginTop: 12 }}>
            <Form.Item
              label="目标容量"
              extra={
                info.host_free_bytes > 0 && targetGb * GB > info.host_free_bytes
                  ? "目标容量大于宿主当前可用空间：稀疏镜像不会立即占满，但请避免容器写满。"
                  : undefined
              }
            >
              <InputNumber
                min={1}
                max={1024}
                precision={0}
                value={targetGb}
                onChange={(v) => setTargetGb(Number(v ?? 1))}
                addonAfter="GB"
                disabled={!info.can_resize}
                style={{ width: 220 }}
              />
            </Form.Item>
          </Form>
          {info.reason && info.can_resize ? (
            <Text type="secondary">{info.reason}</Text>
          ) : null}
        </>
      ) : (
        <Alert type="error" showIcon message="未能读取容器磁盘信息" />
      )}
    </Modal>
  );
}
