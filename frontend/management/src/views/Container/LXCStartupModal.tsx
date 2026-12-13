/** LXC 容器启动策略弹窗：开机自启 + 启动顺序（对齐 PVE onboot / startup order）。 */
import {
  Alert,
  InputNumber,
  Modal,
  Spin,
  Switch,
  Typography,
  message,
} from "antd";
import { useEffect, useState } from "react";
import { getLXCStartup, updateLXCStartup } from "@/api/lxc_startup";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCStartupInfo } from "@/types/container/lxc_startup";
import { reportError } from "@/utils/error";

const { Text } = Typography;

/** 启动策略弹窗：只写容器 config，不启停容器，下次宿主机启动时生效 */
export function LXCStartupModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [info, setInfo] = useState<LXCStartupInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [onboot, setOnboot] = useState(false);
  const [order, setOrder] = useState(100);

  useEffect(() => {
    if (!target) return;
    let cancelled = false;
    setInfo(null);
    setLoading(true);
    void getLXCStartup(target.id)
      .then((next) => {
        if (cancelled) return;
        setInfo(next);
        setOnboot(next.onboot);
        setOrder(next.start_order > 0 ? next.start_order : 100);
      })
      .catch((err) => {
        if (!cancelled) message.error(reportError(err, "读取启动策略失败"));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [target]);

  const save = async () => {
    if (!target || !info) return;
    if (onboot && (order < 1 || order > 100)) {
      message.warning("启动顺序须在 1-100 之间");
      return;
    }
    setLoading(true);
    try {
      const next = await updateLXCStartup({
        name: target.id,
        onboot,
        start_order: onboot ? Math.round(order) : 0,
      });
      message.success(
        next.onboot
          ? `已开启开机自启，启动顺序 ${next.start_order}（下次宿主机启动生效）`
          : "已关闭开机自启（下次宿主机启动生效）",
      );
      onDone();
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存启动策略失败"));
    } finally {
      setLoading(false);
    }
  };

  const current = info?.onboot
    ? info.start_order > 0
      ? `当前已开启自启，启动顺序 ${info.start_order}`
      : "当前已开启自启，启动顺序未设置"
    : "当前未开启开机自启";

  return (
    <Modal
      open={!!target}
      width={560}
      title={`启动策略${target ? ` · ${target.name}` : ""}`}
      onCancel={onClose}
      onOk={() => void save()}
      okText="保存"
      cancelText="取消"
      confirmLoading={loading}
      okButtonProps={{ disabled: !info }}
    >
      <Spin spinning={loading}>
        <Alert
          type="info"
          showIcon
          message={current}
          style={{ marginBottom: 16 }}
        />
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 16,
            padding: "12px 0",
            borderBottom: "1px solid rgba(128,128,128,0.25)",
          }}
        >
          <div>
            <Text strong>宿主机启动时自动启动</Text>
            <br />
            <Text type="secondary">
              开启后由 lxc-autostart 在宿主机启动时拉起容器
            </Text>
          </div>
          <Switch checked={onboot} onChange={setOnboot} />
        </div>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 16,
            padding: "16px 0 8px",
          }}
        >
          <div>
            <Text strong>启动顺序</Text>
            <br />
            <Text type="secondary">
              1-100，数字越小越先启动；仅开启自启时生效
            </Text>
          </div>
          <InputNumber
            min={1}
            max={100}
            value={order}
            disabled={!onboot}
            onChange={(v) => setOrder(Number(v ?? 100))}
            style={{ width: 110 }}
          />
        </div>
        <Alert
          type="warning"
          showIcon
          message="修改只写入容器 config，不会启停容器；下次宿主机启动时由 lxc-autostart 按顺序执行。"
        />
        {info?.delay_seconds ? (
          <Text type="secondary" style={{ display: "block", marginTop: 10 }}>
            当前 lxc.start.delay = {info.delay_seconds}s
          </Text>
        ) : null}
      </Spin>
    </Modal>
  );
}
