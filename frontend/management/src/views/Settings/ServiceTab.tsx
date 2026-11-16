/** 系统设置 — 服务管理：面板重启（输入「重启」二次确认后原地重启进程） */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Input,
  Modal,
  Space,
  Typography,
  message,
} from "antd";
import { RedoOutlined, WarningOutlined } from "@ant-design/icons";
import { restartPanelService } from "@/api/upgrade";
import { waitForPanelAndRedirect } from "@/utils/restart";
import { reportError } from "@/utils/error";

/** 二次确认要求输入的文字 */
const CONFIRM_TEXT = "重启";

export default function ServiceTab() {
  const [open, setOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const [restarting, setRestarting] = useState(false);

  const doRestart = async () => {
    setRestarting(true);
    try {
      const res = await restartPanelService();
      message.info(res.message || "面板即将重启");
      setOpen(false);
      // 轮询面板恢复后跳转（安全入口登录地址由重启响应捎带）
      waitForPanelAndRedirect(res.login_url ?? "");
    } catch (err) {
      message.error(reportError(err, "重启面板失败"));
      setRestarting(false);
    }
  };

  return (
    <Card title="服务管理">
      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        <Alert
          type="warning"
          showIcon
          icon={<WarningOutlined />}
          title="重启面板"
          description="原地重启面板进程（PID 不变，无需 systemd 介入）；重启期间面板短暂不可用，进行中的后台任务会被中断；如有待生效的升级包将顺带生效。"
        />
        <Button
          danger
          type="primary"
          icon={<RedoOutlined />}
          onClick={() => setOpen(true)}
        >
          重启面板
        </Button>
      </Space>
      <Modal
        title="重启面板"
        open={open}
        onCancel={() => {
          if (!restarting) setOpen(false);
        }}
        onOk={doRestart}
        okText="确认重启"
        cancelText="取消"
        okButtonProps={{
          danger: true,
          loading: restarting,
          disabled: confirmText.trim() !== CONFIRM_TEXT,
        }}
        mask={{ closable: false }}
        width={480}
      >
        <Space orientation="vertical" size={12} style={{ width: "100%" }}>
          <Typography.Text>
            重启期间面板将短暂不可用（通常数秒），确认前请确保没有正在执行的后台任务。
          </Typography.Text>
          <Typography.Text>
            请输入「{CONFIRM_TEXT}」以确认操作：
          </Typography.Text>
          <Input
            value={confirmText}
            onChange={(e) => setConfirmText(e.target.value)}
            placeholder={CONFIRM_TEXT}
            onPressEnter={() => {
              if (confirmText.trim() === CONFIRM_TEXT && !restarting) {
                doRestart();
              }
            }}
          />
        </Space>
      </Modal>
    </Card>
  );
}
