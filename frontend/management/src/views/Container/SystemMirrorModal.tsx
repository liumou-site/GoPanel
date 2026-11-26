/**
 * 系统加速应用弹窗：确认（输入「确认重启」）+ 结果（复用 DaemonRestartResult）。
 *
 * 从 MirrorSourcesCard 拆出（单文件 ≤300 行门禁）：系统加速 = 写 daemon.json
 * 的 registry-mirrors + 安全重启，确认口径与 Docker 配置页的重启弹窗一致
 * （后端逐字校验「确认重启」），结果态展示步骤 / 日志 / 报告。
 */
import { useState } from "react";
import { Input, Modal, Typography } from "antd";
import { applyDockerMirrorSystem } from "@/api/container_daemon";
import type { DockerDaemonRestartResult } from "@/types/container/response";
import { reportError } from "@/utils/error";
import DaemonRestartResult from "./DaemonRestartResult";

/** 与后端 docker.RestartConfirmText 一致的安全重启确认文案 */
export const RESTART_CONFIRM_TEXT = "确认重启";

export default function SystemMirrorModal({
  mirrors,
  onClose,
  onDone,
}: {
  /** 待应用的加速地址列表（空数组表示清除系统加速） */
  mirrors: string[];
  onClose: () => void;
  /** 应用完成（成功或失败都刷新） */
  onDone: () => void;
}) {
  const [confirmText, setConfirmText] = useState("");
  const [applying, setApplying] = useState(false);
  const [result, setResult] = useState<DockerDaemonRestartResult | null>(null);

  const close = () => {
    setConfirmText("");
    setResult(null);
    onClose();
  };

  const handleApply = async () => {
    setApplying(true);
    try {
      setResult(await applyDockerMirrorSystem(mirrors, confirmText));
      setConfirmText("");
      onDone();
    } catch (e) {
      reportError(e, "应用系统加速");
    } finally {
      setApplying(false);
    }
  };

  return (
    <Modal
      title={result ? "系统加速应用结果" : "应用为系统加速"}
      open
      width={result ? 760 : 560}
      okText={result ? "关闭" : "确认应用"}
      cancelButtonProps={{ style: result ? { display: "none" } : undefined }}
      okButtonProps={{
        danger: !result,
        disabled: !result && confirmText !== RESTART_CONFIRM_TEXT,
        loading: applying,
      }}
      onOk={result ? close : handleApply}
      onCancel={close}
      destroyOnHidden
    >
      {result ? (
        <DaemonRestartResult result={result} />
      ) : (
        <>
          <p>
            将以下镜像加速地址写入{" "}
            <Typography.Text code>daemon.json</Typography.Text> 的
            registry-mirrors 并<strong>重启 Docker 守护进程</strong>
            （仅修改 registry-mirrors，不影响其他配置项）：
          </p>
          {mirrors.length > 0 ? (
            <ul>
              {mirrors.map((m) => (
                <li key={m}>
                  <Typography.Text code>{m}</Typography.Text>
                </li>
              ))}
            </ul>
          ) : (
            <p>
              将<strong>移除</strong> daemon.json 的 registry-mirrors（恢复
              Docker Hub 官方地址）。
            </p>
          )}
          <p>
            重启将短暂停止全部运行中的容器（开启 Live Restore 时保留），
            执行前会自动备份 daemon.json 并预检，失败自动还原。
          </p>
          <p>
            请输入{" "}
            <Typography.Text strong copyable>
              确认重启
            </Typography.Text>{" "}
            以确认操作：
          </p>
          <Input
            value={confirmText}
            onChange={(e) => setConfirmText(e.target.value)}
            placeholder="确认重启"
            onPressEnter={() => {
              if (confirmText === RESTART_CONFIRM_TEXT) void handleApply();
            }}
          />
        </>
      )}
    </Modal>
  );
}
