/**
 * 重启 Docker 守护进程的二次确认与结果展示弹窗。
 *
 * 单独成文件的原因：重启是配置页里唯一的高危动作，确认文案（「确认重启」）
 * 是后端逐字校验的强约束。把这段确认逻辑与配置表单分开放，改确认口径时
 * 不会误动表单，也让「什么情况下能点确认」这件事一眼可见。
 *
 * 弹窗分两态：确认态（输入文案 + 说明会备份/预检/失败还原）与结果态
 * （交给 DaemonRestartResult 呈现步骤 / 日志 / 报告）。结果态不自动关闭 ——
 * 失败了用户要留着看日志，成功了也该由他自己决定什么时候收起。
 */
import { useState } from "react";
import { Input, Modal, Typography } from "antd";
import { restartDockerDaemon } from "@/api/container";
import type { DockerDaemonRestartResult } from "@/types/container/response";
import { reportError } from "@/utils/error";
import DaemonRestartResult from "./DaemonRestartResult";

/** 需要用户逐字输入的确认文案（与后端 docker.RestartConfirmText 一致） */
const RESTART_CONFIRM_TEXT = "确认重启";

export default function DaemonRestartModal({
  open,
  onCancel,
  onRestarted,
}: {
  open: boolean;
  /** 取消 / 关闭 */
  onCancel: () => void;
  /** 重启成功并恢复就绪后回调（供外部刷新状态） */
  onRestarted?: () => void;
}) {
  const [confirmText, setConfirmText] = useState("");
  const [restarting, setRestarting] = useState(false);
  /** 重启结果（非空时在弹窗内展示步骤 / 日志 / 报告，取代「一句话提示」） */
  const [result, setResult] = useState<DockerDaemonRestartResult | null>(null);

  const close = () => {
    setConfirmText("");
    setResult(null);
    onCancel();
  };

  const handleRestart = async () => {
    setRestarting(true);
    try {
      const res = await restartDockerDaemon(confirmText);
      setConfirmText("");
      setResult(res);
      // 无论成败都刷新一次外部状态：成功要看新配置是否生效，
      // 失败也要看 Docker 现在到底还在不在（这正是还原要回答的问题）
      onRestarted?.();
    } catch (e) {
      reportError(e, "重启 Docker");
    } finally {
      setRestarting(false);
    }
  };

  return (
    <Modal
      title={result ? "Docker 重启结果" : "重启 Docker 守护进程"}
      open={open}
      width={result ? 760 : 520}
      okText={result ? "关闭" : "确认重启"}
      cancelButtonProps={{ style: result ? { display: "none" } : undefined }}
      okButtonProps={{
        danger: !result,
        disabled: !result && confirmText !== RESTART_CONFIRM_TEXT,
        loading: restarting,
      }}
      onOk={result ? close : handleRestart}
      onCancel={close}
      destroyOnHidden
    >
      {result ? (
        <DaemonRestartResult result={result} />
      ) : (
        <>
          <p>
            重启将<strong>停止全部运行中的容器</strong>（守护进程开启 Live
            Restore 时容器保留），期间容器管理不可用，直到 Docker 恢复就绪。
            修改 daemon.json 配置后需重启才能生效。
          </p>
          <p>
            执行前会<strong>自动备份 daemon.json 并预检配置</strong>
            ；若重启失败将自动还原旧配置并重启恢复，结果与 Docker 服务最近 200
            条日志都会一并展示。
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
              if (confirmText === RESTART_CONFIRM_TEXT) void handleRestart();
            }}
          />
        </>
      )}
    </Modal>
  );
}
