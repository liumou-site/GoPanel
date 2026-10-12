/**
 * 重启 Docker 守护进程的二次确认弹窗。
 *
 * 单独成文件的原因：重启是配置页里唯一的高危动作，确认文案（「确认重启」）
 * 是后端逐字校验的强约束。把这段确认逻辑与配置表单分开放，改确认口径时
 * 不会误动表单，也让「什么情况下能点确认」这件事一眼可见。
 */
import { useState } from "react";
import { Input, Modal, Typography } from "antd";
import { restartDockerDaemon } from "@/api/docker";
import { reportError } from "@/utils/error";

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

  const handleRestart = async () => {
    setRestarting(true);
    try {
      const res = await restartDockerDaemon(confirmText);
      Modal.success({
        title: "Docker 已重启",
        content: `守护进程已恢复就绪（耗时 ${res.elapsed_seconds} 秒），新配置已生效`,
      });
      setConfirmText("");
      onRestarted?.();
    } catch (e) {
      reportError(e, "重启 Docker");
    } finally {
      setRestarting(false);
    }
  };

  return (
    <Modal
      title="重启 Docker 守护进程"
      open={open}
      okText="确认重启"
      okButtonProps={{
        danger: true,
        disabled: confirmText !== RESTART_CONFIRM_TEXT,
        loading: restarting,
      }}
      onOk={handleRestart}
      onCancel={onCancel}
      destroyOnHidden
    >
      <p>
        重启将<strong>停止全部运行中的容器</strong>（守护进程开启 Live Restore
        时容器保留），期间容器管理不可用，直到 Docker 恢复就绪。 修改
        daemon.json 配置后需重启才能生效。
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
    </Modal>
  );
}
